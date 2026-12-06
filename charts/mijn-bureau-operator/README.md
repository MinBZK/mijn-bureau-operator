# mijn-bureau-operator

Helm chart for the multi-tenant MijnBureau operator.

```bash
helm install mijn-bureau-operator \
  oci://ghcr.io/minbzk/charts/mijn-bureau-operator \
  --namespace mijn-bureau-operator-system \
  --create-namespace
```

The chart installs the two CRDs, the operator Deployment, and the RBAC required
to provision tenant namespaces, quotas, network policies, and secrets.

> CRDs in `crds/` are installed on the first install and are not upgraded by
> `helm upgrade`. Apply the updated CRDs explicitly during an operator upgrade.

## Values

| Key | Default | Description |
| --- | --- | --- |
| `image.repository` | `ghcr.io/minbzk/mijn-bureau-operator` | Operator image |
| `image.tag` | chart appVersion | Image tag |
| `replicaCount` | `1` | Replica count |
| `leaderElection` | `true` | Enable leader election |
| `metrics.enabled` | `true` | Expose the metrics endpoint |
| `metrics.secure` | `true` | Serve metrics over HTTPS with authn/authz |
| `serviceMonitor.enabled` | `false` | Create a Prometheus Operator ServiceMonitor |
| `resources` | requests `100m/128Mi`, limits `500m/256Mi` | Operator resources |
