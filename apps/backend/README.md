# Backend

Stateless Go BFF for Vyft. Serves the embedded web UI, handles authentication, reads/writes `vyft.dev/v1alpha1` CRDs and Secrets, and streams pod logs, Kubernetes events, and live `ServiceInstance` status.

All persistent state lives in Kubernetes; the operator in `apps/operator` handles all reconciliation.

## Local

```bash
export KUBECONFIG=$(pwd)/.kube/config
pnpm nx run @vyft/backend:dev
```

## Configuration

| Env var | Default | Description |
|---|---|---|
| `ADDR` | `:8080` | HTTP listen address |
| `KUBECONFIG` | `""` | Path to kubeconfig (falls back to in-cluster config) |
| `OPERATOR_NAMESPACE` | `vyft` | Namespace holding pull secrets and webhook secrets |
| `BASIC_AUTH_USER` | `admin` | Basic auth username |
| `BASIC_AUTH_PASS` | `admin` | Basic auth password (empty uses the default) |

## Tests

```bash
go test ./...
```
