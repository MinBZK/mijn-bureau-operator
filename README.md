# mijn-bureau-operator

Kubernetes operator for multi-tenant MijnBureau installations.

One `MijnBureau` resource deploys one full tenant: namespaces, quotas, network
isolation, generated secrets, and later the application charts, data plane, and
identity realm. A `MijnBureauPlatform` resource describes the shared services
that tenants can opt into.

## Status

This is the first milestone. It scaffolds tenants: namespaces, resource quotas,
limit ranges, baseline network policies, and a generated tenant seed. Chart
installation, data plane, identity, and shared services follow in later
milestones.

## Architecture

- Cluster-scoped `MijnBureau` CRD, one per tenant.
- Cluster-scoped `MijnBureauPlatform` CRD, one per installation.
- One namespace per app group: `mb-<tenant>-<app>`.
- One control namespace per tenant: `mb-<tenant>`.
- Dedicated Collabora, ClamAV, and LiveKit namespaces by default:
  `mb-<tenant>-collabora`, `mb-<tenant>-clamav`, `mb-<tenant>-livekit`.
- Shared services are opt-in per tenant and live in platform namespaces.

See [docs/design.md](docs/design.md) for the full model.

## Install

```bash
helm install mijn-bureau-operator \
  oci://ghcr.io/minbzk/charts/mijn-bureau-operator \
  --namespace mijn-bureau-operator-system \
  --create-namespace
```

## Create a platform

```yaml
apiVersion: mijnbureau.nl/v1alpha1
kind: MijnBureauPlatform
metadata:
  name: default
spec:
  sharedServices:
    collabora:
      enabled: false
    clamav:
      enabled: false
    livekit:
      enabled: false
```

Shared services are disabled by default because tenants use dedicated services
by default.

## Create a tenant

```yaml
apiVersion: mijnbureau.nl/v1alpha1
kind: MijnBureau
metadata:
  name: acme
spec:
  displayName: Gemeente Acme
  domain: acme.example.nl
  platformRef: default
  apps:
    preset: full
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

## Status

```bash
kubectl get mijnbureau
```

```text
NAME   READY   PHASE   DOMAIN             AGE
acme   True    Ready   acme.example.nl    2m
```

Conditions report platform availability, configuration validity, namespaces,
quotas, network policies, and secrets.

## Deletion

- `spec.deletionPolicy: Retain` keeps the control namespace and tenant data.
- `spec.deletionPolicy: Delete` removes every tenant namespace.
- App and service namespaces are deleted in both modes.

## Development

```bash
make manifests generate   # regenerate CRDs, RBAC, deepcopy
make test                 # envtest
make lint                 # golangci-lint
make build                # manager binary
make docker-build         # container image
make test-e2e             # Kind e2e
```

## Roadmap

1. Tenant scaffolding (this milestone).
2. Embedded chart bundle and the first app release.
3. CNPG, SeaweedFS, Keycloak realm, and dedicated services.
4. Shared Collabora, ClamAV, and LiveKit with per-tenant registrations.
5. Full preset, observability, and tenant RBAC.

## License

EUPL-1.2. See [LICENSE](LICENSE).
