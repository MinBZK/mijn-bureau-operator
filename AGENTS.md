# mijn-bureau-operator - Agent guide

## Project structure

```text
api/v1alpha1/                 CRD types, markers, deepcopy
cmd/main.go                   manager entrypoint
internal/controller/          reconcilers
internal/tenant/              desired namespaces, quotas, policies, secrets
config/crd/bases/             generated CRDs
config/rbac/role.yaml         generated RBAC
config/samples/               example resources
charts/mijn-bureau-operator/  install chart
test/e2e/                     Kind e2e tests
```

## Critical rules

- Never edit `config/crd/bases/*`, `config/rbac/role.yaml`, or
  `api/v1alpha1/zz_generated.deepcopy.go`. Run `make manifests generate`.
- Keep `// +kubebuilder:scaffold:*` markers.
- Use `kubebuilder create api` and `kubebuilder create webhook` for new kinds.
- The chart RBAC is maintained by hand. Update
  `charts/mijn-bureau-operator/templates/clusterrole.yaml` when RBAC markers
  change.
- The chart CRDs are copied from `config/crd/bases/` after `make manifests`.

## Required checks

```bash
make manifests generate
make test
make lint
make build
helm lint charts/mijn-bureau-operator
helm template mijn-bureau-operator charts/mijn-bureau-operator
```

`make test` downloads envtest binaries on first use.

## API changes

1. Edit `api/v1alpha1/*_types.go`.
2. Run `make manifests generate`.
3. Run `make test`.
4. Update `config/samples/` and `docs/design.md` when the public shape changes.
5. Copy the regenerated CRDs to `charts/mijn-bureau-operator/crds/`.

## Conventions

- EUPL-1.2, SPDX headers.
- Gitmoji commit titles with a scope, for example
  `✨(tenant): add namespace quotas`.
- DCO sign-off on every commit.
- Keep tenant resources labeled with `mijnbureau.nl/tenant`.
- Do not put secrets in logs, status, or the CR spec.
- New behaviour must remain opt-in for downstream installs.
