# mijn-bureau-operator

Kubernetes operator for multi-tenant MijnBureau installations.

One `MijnBureau` resource deploys one tenant: namespaces, quotas, network
isolation, generated secrets, PostgreSQL, Valkey, object storage, the Keycloak
realm, and the first application release. A `MijnBureauPlatform` resource
describes the shared services that tenants consume.

## Status

The operator now:

- Provisions tenant namespaces, quotas, limits, network policies and secrets.
- Installs a per-tenant CloudNativePG cluster and CNPG credentials.
- Installs a per-tenant SeaweedFS object store and creates the app bucket.
- Installs a per-app Valkey for Docs.
- Installs the Docs release in `mb-<tenant>-docs`.
- Creates a Keycloak realm and Docs client when shared Keycloak is enabled.

Shared Collabora, ClamAV, and LiveKit registration is the next milestone.

## Architecture

- Cluster-scoped `MijnBureau` CRD, one per tenant.
- Cluster-scoped `MijnBureauPlatform` CRD, one per installation.
- One namespace per app group: `mb-<tenant>-<app>`.
- One control namespace per tenant: `mb-<tenant>`.
- Dedicated Collabora, ClamAV, and LiveKit namespaces by default.
- Charts are embedded in the operator image from a pinned OCI bundle.
- Helm runs as a per-tenant `ServiceAccount` through impersonation, with a
  namespaced Role limited to the chart resources.
- The operator ClusterRole only creates namespaces, RBAC, quotas, policies and
  secrets. It cannot write workloads, CNPG, or application Secrets directly.
- Shared Keycloak is external. The operator creates realms and clients.

See [docs/design.md](docs/design.md) for the full model.

## Install

```bash
helm install mijn-bureau-operator \
  oci://ghcr.io/minbzk/charts/mijn-bureau-operator \
  --namespace mijn-bureau-operator-system \
  --create-namespace
```

## Chart bundle

The operator embeds the charts pinned in [charts.lock](charts.lock). Build the
image with:

```bash
make charts
make docker-build IMG=ghcr.io/minbzk/mijn-bureau-operator:dev
```

`make build` and `make test` also run `make charts`. The downloaded `.tgz`
files live in `internal/charts/bundle` and are ignored by git.

`make charts` verifies every chart with cosign against [cosign.pub](cosign.pub).
Use `./hack/pull-charts.sh --skip-verify` only for an explicit local exception.

## Create a platform

```yaml
apiVersion: mijnbureau.overheid.nl/v1alpha1
kind: MijnBureauPlatform
metadata:
  name: default
spec:
  identity:
    keycloak:
      enabled: true
      url: https://id.example.nl
      adminSecretRef:
        name: keycloak-admin
        namespace: keycloak
      adminUser: admin
      adminSecretKey: admin-password
      realmPrefix: mb-

  sharedServices:
    collabora:
      enabled: false
    clamav:
      enabled: false
    livekit:
      enabled: false
```

Shared Keycloak must already exist. The operator copies the admin password into
the tenant namespace and runs `keycloak-config-cli` to import the realm. The
copied Secret is deleted after the import attempt.

If Keycloak is outside the cluster, add its CIDR block to every tenant under
`spec.networking.egress.external`. In-cluster Keycloak is allowed automatically
through the admin Secret namespace.

## Create a tenant

```yaml
apiVersion: mijnbureau.overheid.nl/v1alpha1
kind: MijnBureau
metadata:
  name: acme
spec:
  displayName: Gemeente Acme
  domain: acme.example.nl
  platformRef: default
  apps:
    preset: minimal
  deletionPolicy: Retain
  services:
    collabora:
      mode: dedicated
    clamav:
      mode: dedicated
    livekit:
      mode: dedicated
      recording:
        mode: tenantEgress
  resources:
    profile: medium
  secrets:
    mode: generated
  networking:
    egress:
      external:
        # Tenant pods are denied all external HTTPS by default. Add only the
        # CIDR blocks the enabled apps actually need.
        - cidr: 203.0.113.0/24
          ports: [443]
```

```bash
kubectl apply -f tenant.yaml
kubectl get mijnbureau acme
kubectl describe mijnbureau acme
```

The current implementation installs Docs only. Other enabled apps create
namespaces but are not released yet.

## Status

```bash
kubectl get mijnbureau
```

```text
NAME   READY   PHASE   DOMAIN             AGE
acme   True    Ready   acme.example.nl    2m
```

Conditions report platform availability, configuration validity, namespaces,
quotas, network policies, secrets, identity, data plane, and Docs.

## Security defaults

- Every tenant namespace has default-deny ingress and egress.
- Tenant traffic is allowed only inside the tenant, plus DNS and shared Keycloak.
- External egress is explicit through `spec.networking.egress.external`.
- The `default` ServiceAccount in every tenant namespace has
  `automountServiceAccountToken: false`.
- The Keycloak admin password is copied into the tenant namespace only for the
  realm import Job and deleted after every attempt.
- Chart bundles are verified with cosign before they are embedded.
- The operator chart includes a NetworkPolicy and a PodDisruptionBudget.
- Use a dedicated Keycloak admin account with realm-management rights, not the
  master admin.
- Helm runs as a per-tenant identity, so a chart cannot exceed the tenant Role.
- `DataPlaneReady` and `DocsReady` follow real CNPG and Deployment readiness.
- Helm releases are skipped when the chart version and values hash are
  unchanged, so readiness requeues do not re-run migrations.
- The e2e suite provisions a tenant with Docs disabled and checks namespaces,
  network policies, token automount, and tenant Helm RBAC.

## Deletion

- `spec.deletionPolicy: Retain` keeps the control namespace and tenant data.
- `spec.deletionPolicy: Delete` removes every tenant namespace.
- App and service namespaces are deleted in both modes.

## Development

```bash
make verify               # all local quality gates
make charts               # download and cosign-verify the chart bundle
make manifests generate   # regenerate CRDs, RBAC, deepcopy
make test                 # envtest with -race and shuffle
make coverage             # controller coverage threshold
make lint                 # golangci-lint
make govulncheck          # Go vulnerability scan
make shellcheck           # shellcheck hack scripts
make helm-lint            # operator chart
make helm-unittest        # operator chart unit tests
make build                # manager binary
make docker-build         # container image
make test-e2e             # Kind e2e
```

`make verify` is the CI-equivalent gate. It regenerates manifests, runs tests
with the race detector, checks controller coverage at 75%, runs golangci-lint,
helm lint, helm unit tests, shellcheck, govulncheck, and verifies that generated
files and `go.mod`/`go.sum` are current.

`make test` and `make build` require `helm`, `cosign`, and registry access for
the chart bundle.

## Roadmap

1. Tenant scaffolding.
2. Embedded chart bundle and Docs release.
3. CNPG, SeaweedFS, Valkey and Keycloak realm.
4. Shared Collabora, ClamAV, and LiveKit with per-tenant registrations.
5. Full preset, routing, observability, and tenant RBAC.

## License

EUPL-1.2. See [LICENSE](LICENSE).
