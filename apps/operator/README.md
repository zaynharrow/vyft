# Vyft operator

Kubernetes operator for Vyft. Describe a project with four resources in
`vyft.dev/v1alpha1` and get running, reachable apps. GitHub Actions builds the
image; a GitHub webhook tells Vyft to deploy it.

| Kind | Scope | What it is |
|------|-------|------------|
| `Project` | Cluster | Groups Environments and Services; variables for all of them |
| `Environment` | Cluster | A copy of the project, such as `acme-staging`; gets a namespace with the same name |
| `Service` | Cluster | An app, defined once per project: where its image comes from, its port and defaults |
| `ServiceInstance` | Namespaced | A Service in one Environment: the image it runs, replicas, env and domains |

A Service gets one ServiceInstance in every Environment of its project. An
instance either **tracks** a tag, and redeploys when GitHub says a new image is
ready, or is **pinned** to one exact digest. Promoting staging to production
means pinning production to the digest staging runs.

Everything Vyft creates is plain Kubernetes (namespaces, Deployments, Services,
Gateway API HTTPRoutes), so you can inspect it with `kubectl` and keep it if
Vyft is removed.

- [Quickstart: deploy an app from GitHub](#quickstart-deploy-an-app-from-github)
- [Try it locally on kind](#try-it-locally-on-kind)
- [Troubleshooting](#troubleshooting)
- [Configuration](#configuration)
- [API reference](docs/api.md) and [design decisions](docs/decisions.md)
- [Development](#development)

## Quickstart: deploy an app from GitHub

About 15 minutes. You need:

- A Kubernetes 1.30+ cluster that GitHub can reach, with `kubectl` and `helm`.
- A [Gateway API](https://gateway-api.sigs.k8s.io/implementations/)
  implementation (Envoy Gateway, Cilium, Istio, NGINX Gateway Fabric, Traefik,
  ...) and a Gateway with a public address. Vyft works with any of them.
- DNS names pointing at the Gateway: one for your app (`api.example.com`
  below) and one for webhooks (`hooks.example.com`).
- A GitHub repo whose app has a `Dockerfile`, listens on a port and answers
  `GET` on a health path.

### 1. Prepare the Gateway

Vyft attaches routes to one Gateway you own. Its listeners must accept routes
from Vyft's namespaces. Every namespace Vyft creates is labelled
`app.kubernetes.io/managed-by: vyft-operator`; the webhook route lives in
`vyft`.

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: public
  namespace: gateway-system
spec:
  gatewayClassName: <your implementation's class>
  listeners:
    - name: http
      protocol: HTTP
      port: 80
      allowedRoutes:
        namespaces:
          from: All   # or a Selector on the label above plus vyft
```

TLS is configured on the Gateway, for example an HTTPS listener with
cert-manager. Vyft reports `https://` URLs for domains an HTTPS listener serves.

### 2. Install Vyft

Each release publishes the chart and the operator image to GHCR. Pick a
version from the repo's releases:

```bash
helm install vyft oci://ghcr.io/zaynharrow/charts/vyft --version <version> \
  --namespace vyft --create-namespace \
  --set gateway.ref=gateway-system/public \
  --set webhook.route.enabled=true \
  --set webhook.route.hostnames='{hooks.example.com}'
```

To install from source instead, build and push your own image:

```bash
git clone https://github.com/zaynharrow/vyft && cd vyft/apps/operator
make docker-build IMG=ghcr.io/<you>/vyft-operator:dev
docker push ghcr.io/<you>/vyft-operator:dev
helm install vyft ./chart --namespace vyft --create-namespace \
  --set image.repository=ghcr.io/<you>/vyft-operator --set image.tag=dev \
  --set gateway.ref=gateway-system/public \
  --set webhook.route.enabled=true \
  --set webhook.route.hostnames='{hooks.example.com}'
```

If that image is private, add a pull secret with `--set imagePullSecrets[0].name=...`.

### 3. Build with GitHub Actions

Copy [docs/examples/github-actions-build.yml](docs/examples/github-actions-build.yml)
to `.github/workflows/build.yml` in your app's repo and push. It pushes
`ghcr.io/<owner>/<repo>:main` on every push to `main`.

If the package is private (the default for private repos), give Vyft a token
that can read it, a [personal access token](https://github.com/settings/tokens)
with `read:packages`:

```bash
kubectl -n vyft create secret docker-registry ghcr-pull \
  --docker-server=ghcr.io --docker-username=<github user> --docker-password=<token>
```

### 4. Create the webhook secret

```bash
WEBHOOK_SECRET=$(openssl rand -hex 32)
kubectl -n vyft create secret generic github-webhook \
  --from-literal=secret="$WEBHOOK_SECRET"
echo "$WEBHOOK_SECRET"   # you need it in step 6
```

### 5. Describe the app

Save as `acme.yaml`, replacing the repo, image, port and health path, and
apply it with `kubectl apply -f acme.yaml`:

```yaml
apiVersion: vyft.dev/v1alpha1
kind: Project
metadata:
  name: acme
---
apiVersion: vyft.dev/v1alpha1
kind: Environment
metadata:
  name: acme-staging        # always <project>-<something>; also the namespace
spec:
  project: acme
---
apiVersion: vyft.dev/v1alpha1
kind: Environment
metadata:
  name: acme-production
spec:
  project: acme
---
apiVersion: vyft.dev/v1alpha1
kind: Service
metadata:
  name: acme-api            # always <project>-<something>
spec:
  project: acme
  source:
    type: github
    config:
      repo: acme/api                    # owner/name on GitHub
      image: ghcr.io/acme/api           # what the workflow pushes, no tag
      tag: main                         # the tag instances track
      pullSecretName: ghcr-pull         # omit for public images
    trigger:
      type: githubWebhook
      config:
        events: [registry_package]
        secretRef: { name: github-webhook, key: secret }
  port: 8080
  healthCheck:
    path: /healthz
```

Vyft creates both namespaces and an `acme-api` ServiceInstance in each, both
tracking `main`. Watch them come up:

```bash
kubectl get si -A -w
```

They reach `Running` once the image from step 3 exists. If an instance shows
`Failed` or `Pending`, see [Troubleshooting](#troubleshooting).

### 6. Connect GitHub

In the app's repo, open **Settings → Webhooks → Add webhook**:

- **Payload URL**: `https://hooks.example.com/hooks/github`
- **Content type**: `application/json`
- **Secret**: the value from step 4
- **Events**: *Let me select individual events* → **Registry packages**

GitHub sends a ping first; it should get a green check. `registry_package`
fires when the workflow publishes the image. If you push to another registry,
pick **Workflow runs** instead and set `events: [workflow_run]` on the Service;
Vyft then redeploys after every successful workflow run.

### 7. Ship a change

Push a commit to `main`. When the Actions build finishes, GitHub calls Vyft,
which resolves `main` to its new digest and rolls it out to every tracking
instance:

```bash
kubectl -n acme-staging get si acme-api -w -o wide   # watch DIGEST change
```

### 8. Add a domain

Domains belong to one Environment. Add one to production:

```bash
kubectl -n acme-production patch si acme-api --type=merge \
  -p '{"spec":{"domains":["api.example.com"]}}'
kubectl -n acme-production get si acme-api   # URL column shows the address
```

### 9. Promote

Pin production to the exact image staging runs. Production then ignores new
images until the next promotion:

```bash
DIGEST=$(kubectl -n acme-staging get si acme-api -o jsonpath='{.status.digest}')
kubectl -n acme-production patch si acme-api --type=merge \
  -p "{\"spec\":{\"release\":{\"type\":\"pin\",\"config\":{\"digest\":\"$DIGEST\"}}}}"
```

To make production track `main` again:

```bash
kubectl -n acme-production patch si acme-api --type=merge \
  -p '{"spec":{"release":{"type":"track","config":null}}}'
```

## Try it locally on kind

One command creates a kind cluster, builds the operator image, installs it with
Helm and deploys [config/samples/podinfo.yaml](config/samples/podinfo.yaml), two
podinfo Services in staging and production:

```bash
make e2e        # or hack/e2e-kind.sh; CLEANUP=1 deletes the cluster after
```

It installs the Gateway API CRDs and a Gateway but no Gateway implementation,
so routes are created but not served.

## Troubleshooting

Start with the instance's conditions and events:

```bash
kubectl -n <environment> describe si <service>
kubectl -n vyft logs deploy/vyft
```

The `Ready` condition's reason says what is wrong:

| Reason | Meaning | Fix |
|---|---|---|
| `ResolveFailed` | The tag could not be resolved; the message has the registry error | Check `image` and `tag`, that the image was pushed, and the pull secret. A running instance keeps its last image. Retried every 30s |
| `PullSecretNotFound` | `pullSecretName` does not exist in `vyft` | Create it there (step 3) |
| `DependencyNotReady` | A `serviceRef` points at a Service with no instance or output yet in this Environment | Create that Service; `url` outputs also need domains |
| `RolloutFailed` | The Deployment missed its progress deadline | `kubectl -n <environment> describe deploy <service>`; often a failing health check or crash |
| `GatewayNotConfigured` | The instance has domains but the Gateway API CRDs or `gateway.ref` are missing | Install a Gateway API implementation, set `gateway.ref`, restart the operator |
| `GatewayNotFound` | `gateway.ref` names a Gateway that does not exist | Create it or fix `gateway.ref` |
| `RouteNotAccepted` | The Gateway rejected the HTTPRoute; the message says why | Usually the listener's `allowedRoutes` excludes the namespace |
| `ServiceNotFound`, `EnvironmentNotFound`, `ProjectMismatch` | The instance points at a missing Service, sits in a namespace that is not an Environment, or mixes projects | Fix the instance or create what is missing |
| `ProjectNotFound`, `NamespaceConflict` | On Environments: the Project is missing, or a namespace with the Environment's name already exists and is not Vyft's | Create the Project, or rename the Environment |

Webhook problems show up on the GitHub side (**Settings → Webhooks → Recent
deliveries**) and as `InvalidSignature` events on the Service when the secret
does not match. Failed deliveries can be redelivered from there; Vyft does not
poll registries.

## Configuration

Chart values ([chart/values.yaml](chart/values.yaml) has all of them):

| Value | Default | What it does |
|---|---|---|
| `gateway.ref` | `""` | Gateway that domains attach to, `namespace/name` or `namespace/name/listener` |
| `webhook.enabled` | `true` | Serve the GitHub webhook receiver at `/hooks/github` |
| `webhook.route.enabled` | `false` | Expose the receiver through an HTTPRoute |
| `webhook.route.hostnames` | `[]` | Hostnames for that route |
| `webhook.route.parentRefs` | `[]` | Gateway for that route; defaults to `gateway.ref` |
| `image.repository`, `image.tag` | `ghcr.io/zaynharrow/vyft/operator`, chart version | Operator image |
| `ui.enabled` | `true` | Deploy the web UI (`svc/vyft-ui`, port 8080) |
| `ui.image.repository`, `ui.image.tag` | `ghcr.io/zaynharrow/vyft/backend`, chart version | UI image |
| `ui.auth.username`, `ui.auth.password` | `admin`, empty (built-in `admin`) | UI basic auth; password required with `ui.route.enabled` |
| `ui.route.enabled`, `ui.route.hostnames`, `ui.route.parentRefs` | `false`, `[]`, `[]` (gateway.ref) | Expose the UI through an HTTPRoute |
| `replicaCount`, `leaderElection` | `1`, `true` | Replicas; only the leader reconciles, all serve webhooks |
| `logLevel` | `info` | `debug`, `info` or `error` |

Pull and webhook Secrets referenced by Services live in the release namespace.

Helm installs the CRDs from `chart/crds` on first install only and never
deletes them, so uninstalling keeps your projects. Before `helm upgrade`, run
`kubectl apply --server-side -f chart/crds`.

The operator binary's flags, for running it outside the chart:
`--gateway`, `--operator-namespace`, `--webhook-bind-address` (`:9000`),
`--metrics-bind-address` (`:8080`), `--health-probe-bind-address` (`:8081`),
`--leader-elect`.

## Development

Requires Go and `make`; `make e2e` also needs Docker and Helm.

```bash
make            # manifests generate fmt vet lint test
make test       # all tests, against a local API server (envtest)
make docs       # regenerate docs/api.md from the CRDs
make e2e        # install on kind and deploy the samples
make install    # apply the CRDs to the current cluster
make run ARGS=--gateway=gateway-system/public   # run against the current cluster
```

- `api/v1alpha1`: the types. Each file in `testdata/invalid` starts with
  `# error: <message>` and must be rejected with that message;
  `TestEveryRuleCovered` fails if a CEL rule has no test.
- `internal/controller`: the four controllers, tested against envtest with an
  in-memory registry. envtest has no garbage collector or namespace controller,
  so cascading deletes are checked through owner references and on kind.
- `internal/webhook`: the GitHub webhook receiver.
- `chart/`: the Helm chart. `make manifests` copies the generated CRDs and
  ClusterRole into it and regenerates `docs/api.md`.
- `docs/decisions.md`: every choice the Milestone 1 plan left open, and every
  schema change.
