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
- The Helm SDK installs the charts with the operator service account. The
  operator ClusterRole therefore includes the resources the charts create.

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
6. The Docs values use the shared Keycloak issuer and realm.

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
- `allow-https` on 443.

The allow-tenant policy covers cross-namespace traffic inside the tenant, which
is how Docs reaches PostgreSQL and SeaweedFS in `mb-<tenant>` and Keycloak over
HTTPS. Later milestones add ingress from the gateway namespace and shared
service access.

Cross-tenant traffic is blocked because tenant labels do not match.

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
5. Create baseline NetworkPolicies.
6. Generate the tenant seed Secret once.
7. Derive per-app secrets from the tenant seed.
8. Install PostgreSQL credentials, the CNPG cluster, SeaweedFS, and Valkey.
9. Import the Keycloak realm and Docs client when shared Keycloak is enabled.
10. Install the Docs release and record its endpoint.
11. Report conditions and phase.

Conditions: `PlatformReady`, `ConfigurationValid`, `NamespacesReady`,
`QuotasReady`, `NetworkPoliciesReady`, `SecretsReady`, `IdentityReady`,
`DataPlaneReady`, `DocsReady`, and the aggregate `Ready`.

Shared service registration is the next milestone.

## Deletion

- `Retain`: delete app and service namespaces, keep `mb-<tenant>`.
- `Delete`: delete every tenant namespace.
- A finalizer issues namespace deletions and is removed immediately. The
  operator does not wait for namespace termination.

## Security

- Tenant secrets are derived from a per-tenant seed and never shared.
- The operator has a dedicated ClusterRole with the namespaced resources the
  charts create. It is not cluster-admin.
- Tenants get a separate seed; there is no global master password.
- The Keycloak admin password is copied into the tenant namespace only for the
  realm import Job.
- Client secrets are passed through a Kubernetes Secret, not the realm ConfigMap.
- Pod Security Admission is `restricted`.
- Shared services are opt-in and documented as a trust boundary.
