# mijn-bureau-operator - Agent guide

## Project structure

```text
api/v1alpha1/                 CRD types, markers, deepcopy
cmd/main.go                   manager entrypoint
internal/charts/              embedded chart bundle loader
internal/helm/                Helm SDK installer
internal/controller/          reconcilers
internal/tenant/              desired namespaces, quotas, policies, secrets, values
config/crd/bases/             generated CRDs
config/rbac/role.yaml         generated RBAC
config/samples/               example resources
charts/mijn-bureau-operator/  install chart
test/e2e/                     Kind e2e tests
charts.lock                   pinned chart bundle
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
make charts
make manifests generate
make test
make coverage
make lint
make govulncheck
make shellcheck
make helm-lint
make helm-unittest
make build
helm template mijn-bureau-operator charts/mijn-bureau-operator
```

After committing, run `make verify` to execute the full CI quality gate,
including the generated-file and `go.mod`/`go.sum` checks.

`make test` downloads envtest binaries and the chart bundle on first use. It
requires `helm`, `cosign`, and registry access. The embedded chart bundle is
ignored by git; `make build`, `make test` and `make docker-build` run
`make charts`. Every chart is verified against `cosign.pub`.

Docs golden tests are not included in this gate yet. When adding one, use a
`testdata/<name>.golden.yaml` file and support a `-update` flag.

## API changes

1. Edit `api/v1alpha1/*_types.go`.
2. Run `make manifests generate`. This also copies the CRDs into the Helm chart.
3. Run `make test`.
4. Update `config/samples/` and `docs/design.md` when the public shape changes.
5. When RBAC markers change, update
   `charts/mijn-bureau-operator/templates/clusterrole.yaml` from
   `config/rbac/role.yaml`.

## Chart bundle

- Update `charts.lock` when a chart version changes.
- Run `make charts` before building the image.
- Never commit `internal/charts/bundle/*.tgz`.
- Helm runs as the per-tenant identity from
  `internal/tenant/helm_rbac.go`. Add new chart resource types to
  `HelmRoleRules` instead of widening the operator ClusterRole.
- The operator ClusterRole is intentionally limited to namespace, RBAC, quota,
  network policy, secret, and readiness permissions. Do not add workload write
  permissions back.
- `hack/pull-charts.sh` verifies charts with cosign. Do not add a bypass to CI.
- Tenant egress is explicit. Do not add a blanket HTTPS egress policy.
- The Keycloak admin Secret and the generated realm Secret and ConfigMap must be
  deleted after the import attempt.
- The `default` ServiceAccount in every tenant namespace must keep
  `automountServiceAccountToken: false`.
- `DataPlaneReady` and `DocsReady` must be based on the readiness checks in
  `internal/controller/mijnbureau_controller.go`, not on Helm returning.
- The envtest suite loads `test/crds` for the minimal CNPG `Cluster` CRD. Keep it
  in sync with the readiness code.
- `gosec` and `errorlint` are enabled. Fix findings instead of excluding broad
  paths.

## Conventions

- EUPL-1.2, SPDX headers.
- Gitmoji commit titles with a scope, for example
  `✨(tenant): add namespace quotas`.
- DCO sign-off on every commit.
- Keep tenant resources labeled with `mijnbureau.overheid.nl/tenant`.
- Do not put secrets in logs, status, or the CR spec.
- New behaviour must remain opt-in for downstream installs.
