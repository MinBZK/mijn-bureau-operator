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

## Namespace layout

| Namespace | Purpose |
| --- | --- |
| `mb-<tenant>` | Control namespace, tenant seed, CNPG, SeaweedFS, Keycloak import, backups |
| `mb-<tenant>-<app>` | One namespace per app group |
| `mb-<tenant>-collabora` | Dedicated Collabora |
| `mb-<tenant>-clamav` | Dedicated ClamAV |
| `mb-<tenant>-livekit` | Dedicated LiveKit and Egress |

All namespaces carry `mijnbureau.nl/tenant=<tenant>`, the app and service labels
where relevant, and Pod Security Admission labels set to `restricted`.

## Network model

Each tenant namespace gets:

- `default-deny` for ingress and egress.
- `allow-tenant` for traffic between namespaces with the same tenant label.
- `allow-dns` to `kube-system` on 53.
- `allow-https` on 443.

Later milestones add:

- Ingress from the gateway namespace.
- Egress to the control namespace for PostgreSQL and S3.
- Egress to shared Keycloak and shared services.
- Cross-namespace FQDNs in chart values.

Cross-tenant traffic is blocked because tenant labels do not match.

## Data plane

- One CNPG cluster per tenant in `mb-<tenant>`, with one `Database` per app.
- One SeaweedFS per tenant in `mb-<tenant>`, with one bucket per app.
- Valkey per app in the app namespace.
- Keycloak is shared by default; each tenant gets a realm.
- Dedicated Collabora, ClamAV, and LiveKit live in their own tenant namespaces.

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
7. Report conditions and phase.

Later milestones add data plane, identity, Helm releases, and shared service
registration between steps 6 and 7.

## Deletion

- `Retain`: delete app and service namespaces, keep `mb-<tenant>`.
- `Delete`: delete every tenant namespace.
- A finalizer issues namespace deletions and is removed immediately. The
  operator does not wait for namespace termination.

## Security

- Tenant secrets are generated per tenant and never shared.
- The operator has a dedicated ClusterRole with namespaced resource permissions.
- Tenants get a separate seed; there is no global master password.
- Pod Security Admission is `restricted`.
- Shared services are opt-in and documented as a trust boundary.
