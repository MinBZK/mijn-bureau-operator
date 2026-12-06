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
the tenant namespace and runs `keycloak-config-cli` to import the realm.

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

## Deletion

- `spec.deletionPolicy: Retain` keeps the control namespace and tenant data.
- `spec.deletionPolicy: Delete` removes every tenant namespace.
- App and service namespaces are deleted in both modes.

## Development

```bash
make charts               # download the pinned chart bundle
make manifests generate   # regenerate CRDs, RBAC, deepcopy
make test                 # envtest
make lint                 # golangci-lint
make build                # manager binary
make docker-build         # container image
make helm-lint            # operator chart
make test-e2e             # Kind e2e
```

`make test` and `make build` require `helm` and registry access for the chart
bundle.

## Roadmap

1. Tenant scaffolding.
2. Embedded chart bundle and Docs release.
3. CNPG, SeaweedFS, Valkey and Keycloak realm.
4. Shared Collabora, ClamAV, and LiveKit with per-tenant registrations.
5. Full preset, routing, observability, and tenant RBAC.

## License

EUPL-1.2. See [LICENSE](LICENSE).
