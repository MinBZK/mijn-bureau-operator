# Multi-tenant MijnBureau design

## Goals

- One `MijnBureau` manifest deploys one complete tenant.
- Tenants are isolated by namespaces, network policies, quotas, RBAC, and
  per-tenant secrets.
- Shared platform services are installed once and consumed by opt-in tenants.
- The operator is self-contained: it embeds a signed chart bundle and does not
  require ArgoCD or Flux at runtime.
- The model works in air-gapped clusters with a mirrored chart bundle.

## Non-goals

- Dedicated control planes per tenant.
- Running Helmfile inside the cluster.
- Replacing the existing single-install Helmfile path in this milestone.

## API

Two cluster-scoped resources:

- `MijnBureauPlatform` describes shared services and platform defaults.
- `MijnBureau` describes one tenant.

A tenant defaults to:

- `apps.preset: full`
- `deletionPolicy: Retain`
- `resources.profile: medium`
- `services.collabora.mode: dedicated`
- `services.clamav.mode: dedicated`
- `services.livekit.mode: dedicated`
- `services.livekit.recording.mode: tenantEgress`
- `secrets.mode: generated`

## Chart bundle

- `charts.lock` pins the charts the operator embeds.
- `make charts` pulls them from `oci://ghcr.io/mijnbureau/charts` into
  `internal/charts/bundle`.
- The `.tgz` files are ignored by git and embedded with `//go:embed`.
- The operator image is built after `make charts`; the release workflow does
  this automatically.
- The Helm SDK installs the charts as a per-tenant ServiceAccount. The operator
  creates `<tenant>-helm` plus a Role and RoleBinding in every tenant namespace.
- The operator ClusterRole only creates namespaces, RBAC, quotas, network
  policies, secrets, and read-only readiness resources. It cannot write
  workloads, CNPG, or application resources directly.
- Helm uses `KubeAsUser` impersonation. The operator ServiceAccount has
  `impersonate` on serviceaccounts.
- A release is skipped when the chart version and values hash label match, so
  readiness requeues do not re-run Helm hooks or migrations.

## Identity

Shared Keycloak is an external platform dependency. The platform CR carries the
Keycloak URL, admin Secret reference, admin user, and realm prefix.

When `identity.keycloak.enabled` is true:

1. The operator reads the admin password from the platform Secret.
2. It copies the password into a tenant Secret in `mb-<tenant>`.
3. It runs `keycloak-config-cli` to import a realm named
   `<realmPrefix><tenant>`.
4. The realm contains a Docs client with the tenant redirect URIs.
5. The client secret is passed through `import.secrets` and never stored in the
   ConfigMap.
6. The admin Secret and the generated realm Secret and ConfigMap are deleted
   after every import attempt.
7. The Docs values use the shared Keycloak issuer and realm.

Use a dedicated Keycloak admin account with `manage-realm` and
`manage-clients` rights restricted to `mb-*` realms. The platform controller
emits a warning event when the configured admin user is the master `admin`.

## Namespace layout

| Namespace | Purpose |
| --- | --- |
| `mb-<tenant>` | Control namespace, tenant seed, CNPG, SeaweedFS, Keycloak import, backups |
| `mb-<tenant>-<app>` | One namespace per app group |
| `mb-<tenant>-collabora` | Dedicated Collabora |
| `mb-<tenant>-clamav` | Dedicated ClamAV |
| `mb-<tenant>-livekit` | Dedicated LiveKit and Egress |

All namespaces carry `mijnbureau.overheid.nl/tenant=<tenant>`, the app and service labels
where relevant, and Pod Security Admission labels set to `restricted`.

## Network model

Each tenant namespace gets:

- `default-deny` for ingress and egress.
- `allow-tenant` for traffic between namespaces with the same tenant label.
- `allow-dns` to `kube-system` on 53.
- `allow-keycloak` to the shared Keycloak namespace on 443, 80 and 8080.
- `allow-external` for the CIDR blocks in `spec.networking.egress.external`.

There is no universal HTTPS egress. A tenant that needs an external LLM, STT,
SMTP, or S3 endpoint must declare the CIDR block in:

```yaml
spec:
  networking:
    egress:
      external:
        - cidr: 203.0.113.0/24
          ports: [443]
          protocol: TCP
```

The allow-tenant policy covers cross-namespace traffic inside the tenant, which
is how Docs reaches PostgreSQL and SeaweedFS in `mb-<tenant>`.

In-cluster Keycloak is allowed automatically through the admin Secret namespace.
If Keycloak runs outside the cluster, add its CIDR block to every tenant's
`spec.networking.egress.external`.

The `default` ServiceAccount in every tenant namespace is updated with
`automountServiceAccountToken: false`. Cross-tenant traffic is blocked because
tenant labels do not match.

## Data plane

- One CNPG cluster per tenant in `mb-<tenant>`, named `<tenant>-pg`.
- One `Database` for Docs and one for yhub, both owned by the Docs role.
- One SeaweedFS per tenant in `mb-<tenant>`, named `<tenant>-seaweedfs`.
- One bucket per app, currently `docs`.
- Valkey per app in the app namespace, currently `docs-valkey`.
- Keycloak is shared; each tenant gets a realm.
- Dedicated Collabora, ClamAV, and LiveKit live in their own tenant namespaces.

The data plane is installed with Helm in this order:

1. `cnpg-cluster-credentials`
2. `cluster`
3. `seaweedfs`
4. `valkey`

Docs is installed after the data plane and the Keycloak realm import.

## Shared services

Each service supports `mode: dedicated`, `mode: shared`, or `mode: external`.

Shared services are installed by the platform controller from the embedded chart
bundle into `mijnbureau-shared-<service>`. They are disabled by default.

### ClamAV

- Shared `clamd` endpoint, no credentials.
- NetworkPolicy allows tenant namespaces only.
- No tenant registration.
- Risk: noisy-neighbour DoS. Tenants that need availability isolation use
  `dedicated`.

### Collabora

- Shared Collabora with a generated `coolwsd.xml` alias group per tenant.
- Adding or removing a tenant updates the ConfigMap and rolls Collabora.
- WOPI allowlists are the isolation boundary.
- Dedicated mode removes the shared rollout blast radius.

### LiveKit

- Shared LiveKit server with one API key per tenant in the keys Secret.
- Adding or removing a tenant updates the Secret and rolls LiveKit.
- Room names are tenant-prefixed.
- Shared LoadBalancer IPs and UDP ports are shared by all tenants.

#### Recording constraint

Egress workers form a pool. The LiveKit server assigns jobs to any available
worker, so a worker with tenant A's S3 credentials can receive tenant B's job.
Per-tenant Egress is therefore only safe with a dedicated LiveKit server.

For shared LiveKit, recordings use one of:

- `sharedEgress`: one platform Egress pool, each request carries the tenant's S3
  output.
- `sharedBucket`: one pool writes to a shared bucket under a tenant prefix.
- `disabled`: no recordings on shared LiveKit.

`tenantEgress` is rejected by CRD validation when `livekit.mode: shared`.

## Reconciliation

1. Validate the tenant name, platform reference, and secrets mode.
2. Wait for the referenced platform.
3. Create namespaces with labels and Pod Security Admission.
4. Create ResourceQuota and LimitRange per namespace.
5. Disable token automount on the `default` ServiceAccount in every namespace.
6. Create baseline NetworkPolicies with explicit Keycloak and external egress.
7. Generate the tenant seed Secret once.
8. Derive per-app secrets from the tenant seed.
9. Install PostgreSQL credentials, the CNPG cluster, SeaweedFS, and Valkey.
10. Wait for the CNPG `Cluster` Ready condition before continuing.
11. Import the Keycloak realm and Docs client when shared Keycloak is enabled.
12. Install the Docs release.
13. Wait for every Docs Deployment to be available.
14. Record the endpoint and report conditions and phase.

While waiting, the controller requeues after 15 or 30 seconds. The Helm client
skips unchanged releases, so the wait does not re-run migrations or hooks.

Conditions: `PlatformReady`, `ConfigurationValid`, `NamespacesReady`,
`QuotasReady`, `ServiceAccountsReady`, `NetworkPoliciesReady`,
`SecretsReady`, `IdentityReady`, `DataPlaneReady`, `DocsReady`, and the
aggregate `Ready`.

Shared service registration is the next milestone.

## Deletion

- `Retain`: delete app and service namespaces, keep `mb-<tenant>`.
- `Delete`: delete every tenant namespace.
- A finalizer issues namespace deletions and is removed immediately. The
  operator does not wait for namespace termination.

## Security

- Tenant secrets are derived from a per-tenant seed and never shared.
- Helm runs as a per-tenant ServiceAccount through impersonation. The operator
  ClusterRole is not cluster-admin and cannot write application workloads.
- The e2e suite provisions a tenant with Docs disabled and checks namespaces,
  network policies, token automount, and tenant Helm RBAC.
- Tenants get a separate seed; there is no global master password.
- The Keycloak admin password is copied into the tenant namespace only for the
  realm import Job and deleted after the attempt.
- Client secrets are passed through a Kubernetes Secret, not the realm ConfigMap.
- Chart bundles are verified with cosign against `cosign.pub` before embedding.
- Pod Security Admission is `restricted`.
- The `default` ServiceAccount disables token automount in every tenant namespace.
- External egress is explicit by CIDR; there is no blanket HTTPS rule.
- The operator chart ships a NetworkPolicy and a PodDisruptionBudget.
- Shared services are opt-in and documented as a trust boundary.
