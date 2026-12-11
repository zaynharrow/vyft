# Decisions log

Choices not spelled out in the Milestone 1 plan, and deliberate changes to the
CRD schema. Newest last.

Where Milestone 1 differs from the plan:

- **Schema additions**: `ServiceInstance.status.image` (12) and
  `status.lastResolvedRequest` (2); short name `si` (15).
- **Schema restrictions**: Project and Environment variables accept plain
  values only (3); names are DNS-1035 labels and Project names at most 61
  characters (4); `image` has no tag (5).
- **Domains** use Gateway API HTTPRoutes instead of Ingress, and the
  `--ingress-class` and `--cluster-issuer` flags became `--gateway` (17).
- **Secrets** referenced by Services live in the operator's namespace (1).

## 1. Secrets referenced by cluster-scoped Services live in the operator's namespace

`Service` is cluster-scoped, so `spec.source.config.pullSecretName` and
`spec.source.trigger.config.secretRef` have no namespace of their own.

- **Webhook secret**: read from the operator's namespace.
- **Pull secret**: a `kubernetes.io/dockerconfigjson` Secret in the operator's
  namespace. The operator uses it to resolve tags to digests and copies it into
  each Environment's namespace so pods can pull.
- **`secretRef` in `env`**: resolved in the Environment's namespace, so each
  Environment can hold its own value under the same name.

## 2. Webhook requests are stored as an annotation, not in memory

The receiver patches `vyft.dev/resolve-requested: <X-GitHub-Delivery>` onto
every tracking ServiceInstance of the matching Services. The controller
resolves the tag again only when the annotation differs from
`status.lastResolvedRequest`, then records it there.

This keeps Kubernetes the only datastore, survives operator restarts, dedupes
repeated deliveries across replicas, and lets ordinary resyncs tell "resolve
again" apart from "nothing changed".

## 3. Project and Environment variables are plain values only

The plan merges Project and Environment variables into one Secret per
Environment. A Secret can hold values but not references, so `valueFrom` is
rejected on `Project.spec.variables` and `Environment.spec.variables` at apply
time. They reuse the `EnvVar` type so the restriction can be lifted later
without a schema break. `valueFrom` is available on Service and ServiceInstance
`env`.

## 4. Names are DNS-1035 labels

Project, Environment and Service names must match `^[a-z]([-a-z0-9]*[a-z0-9])?$`.
Environment names become namespace names and Service names become core Service
names, which must start with a letter. Project names are at most 61 characters
so `<project>-<x>` can fit in 63.

The plan's prefix rule allows collisions such as project `acme` with
environment `acme-prod-staging` and project `acme-prod` with environment
`acme-prod-staging`. Cluster-wide name uniqueness rejects the second one; this
is accepted for v1alpha1.

## 5. Image is a repository without tag, including the registry host

`spec.source.config.image` must have at least one `/` and no tag or digest, for
example `ghcr.io/acme/api` or `docker.io/library/redis`. The tag lives in
`spec.source.config.tag`, which defaults to `latest`.

## 6. Defaults

`Service.spec.replicas` defaults to 1 and `trigger.config.events` to
`[registry_package]`. ServiceInstance overrides have no defaults, so an unset
field always means "use the Service's value".

## 7. `source.config` is one typed struct

`source.type` and `trigger.type` each have one value today. `config` is a
typed struct rather than a free-form object, so it is fully validated. New
types add optional fields to `config`, with CEL rules tying them to `type`.

## 8. Scaffold trimmed from Kubebuilder v4

The layout follows Kubebuilder v4 (`api/`, `cmd/`, `config/`, `PROJECT`), but
the kustomize overlays are left out because Phase 5 ships a Helm chart. Tests
use the standard `testing` package with envtest instead of Ginkgo.

All resources are in the `vyft` category, so `kubectl get vyft -A` lists them.
Because the Go kind `Service` clashes with core Services, use
`kubectl get services.vyft.dev`.

## 9. How the operator writes

- **Objects it creates** (Namespace, Secret, Deployment, Service, HTTPRoute)
  are written with typed server-side apply, field manager
  `vyft-operator`, and a controller owner reference.
- **Status** is written with server-side apply on the status subresource,
  using an unstructured apply built from the typed status. Fields the operator
  stops setting are removed. Generated apply configurations are not used
  because controller-gen's `applyconfiguration` generator fails on Windows
  paths; this can be revisited.
- **An Environment's own metadata** (finalizer, owner reference to the Project)
  is changed with a merge patch with optimistic locking. Server-side apply is
  avoided here because applying to an object that was just deleted would try
  to create it.

## 10. Environment namespaces

The namespace gets the `vyft.dev/project` and `vyft.dev/environment` labels and
a controller owner reference to the Environment. The owner reference lets the
controller watch its namespaces; the `vyft.dev/namespace` finalizer does the
actual delete, and is removed only once the namespace is fully gone, so a
recreated Environment never adopts a terminating namespace.

A namespace that exists without a matching `vyft.dev/environment` label is
never modified or deleted; the Environment reports `NamespaceConflict`.

## 11. Secret cache

The operator caches only Secrets labelled
`app.kubernetes.io/managed-by: vyft-operator`. User Secrets, such as the pull
and webhook secrets, are read directly from the API server when needed, so
the operator does not hold every Secret in the cluster in memory.

## 12. `status.image` on ServiceInstance (schema addition)

`status.image` holds the full reference the instance runs:
`image:tag@digest` for track releases and `image@digest` for pin releases. The
Deployment uses it as is. It lets the controller see that a Service's image or
tag changed, which `status.digest` alone cannot show.

A tracking instance resolves its tag again when `status.image` no longer
matches the Service's image and tag, when the instance's generation changed,
when `vyft.dev/resolve-requested` differs from `status.lastResolvedRequest`,
or when the last attempt failed. There is no polling.

## 13. When resolving or deploying fails

- **Tag cannot be resolved, nothing running yet**: phase `Failed`, reason
  `ResolveFailed`; retried every 30 seconds.
- **Tag cannot be resolved, an image is already running**: the last good image
  keeps running; phase stays `Running`, `Ready` is false with the resolve
  error; retried every 30 seconds.
- **Pull secret missing**: phase `Pending`, reason `PullSecretNotFound`;
  retried every 30 seconds, since Secrets in the operator namespace are not
  watched.
- **serviceRef output missing**: phase `Pending`, reason `DependencyNotReady`;
  nothing is deployed until it resolves. The `url` output is empty without
  domains, so a serviceRef to it waits until the other instance has one.
- **Rollout exceeds its progress deadline**: phase `Failed`, reason
  `RolloutFailed`.

## 14. Deployment details

- Project and Environment variables reach pods through `envFrom` on the
  `vyft-environment-variables` Secret. Service and instance `env` are set as
  `env`, which Kubernetes gives precedence, so the merge order is Project,
  Environment, Service, instance.
- The pod template carries `vyft.dev/variables-hash`, a hash of that Secret, so
  changing a Project or Environment variable rolls the pods.
- Resources are applied as both requests and limits. Instance overrides merge
  over Service defaults field by field.
- A health check sets an HTTP readiness probe (every 5s) and liveness probe
  (every 10s, 6 failures).
- The pull secret is copied into the Environment namespace as
  `<instance>-pull`, owned by the instance, so instances never share a copy.
- Outputs: `host` is `<name>.<namespace>.svc`, `internalUrl` is
  `http://<host>:<port>`, and `url` is the first domain, `https` when the
  Gateway listener serving it is HTTPS (see 17).

## 15. Service instances

The Service controller creates instances only in Environments whose phase is
`Active`, with `release: {type: track}` and no tag, so they follow the
Service's tag. Instances get a controller owner reference to the Service.
Existing instances are never changed. A deleted instance is recreated, because
every Environment of the project gets one.

ServiceInstance has the short name `si` (`kubectl get si -A`).

## 16. Webhook receiver

- Served by the operator binary on `--webhook-bind-address` (default `:9000`)
  at `/hooks/github`, on every replica, not only the leader. It only writes
  idempotent annotations, so replicas can share traffic.
- The repository in the unverified body only selects which Services' secrets
  to try. A request is accepted if any matching Service's secret signed it,
  and only those Services deploy. Requests that no secret verifies, including
  ones for unknown repositories, get 401; matching Services get an
  `InvalidSignature` Warning Event (events.k8s.io).
- Deploy events: `registry_package` with action `published`, and
  `workflow_run` with action `completed` and conclusion `success`, each only
  if listed in the Service's `trigger.config.events`. Other verified events
  get 202 "ignored"; `ping` gets 200.
- The annotations are written before responding (well under a second). A
  write failure returns 500 so the delivery shows as failed on GitHub and can
  be redelivered. Instances already annotated with the delivery ID are
  skipped, which dedupes repeated deliveries without any stored state.
- GHCR can send several `registry_package` deliveries for one build (one per
  pushed tag or platform). Each resolves the tag again; the Deployment only
  changes when the digest does.

## 17. Domains use the Gateway API, not Ingress

Domains are served through a Gateway API `HTTPRoute` per ServiceInstance
instead of an Ingress, so Vyft works with any conformant implementation
(Envoy Gateway, Cilium, Istio, NGINX Gateway Fabric, Traefik and others)
without implementation-specific annotations. This replaces the plan's
"Ingress when domains are set" and the `--ingress-class` and
`--cluster-issuer` flags.

- The cluster admin provides one Gateway; the operator is pointed at it with
  `--gateway namespace/name`, or `namespace/name/listener` to attach to a
  single listener. Its listeners must allow routes from Environment
  namespaces, for example `allowedRoutes.namespaces.from: Selector` with
  `app.kubernetes.io/managed-by: vyft-operator`, a label every Environment
  namespace has.
- The HTTPRoute is named after the instance, owned by it, attaches to that
  Gateway, lists the instance's domains as hostnames, and sends all traffic to
  the internal Service. It is deleted when the domains are removed.
- TLS is the Gateway's job: certificates are configured on its listeners, for
  example with cert-manager's Gateway support. `status.url` uses `https` when
  an HTTPS listener matches the first domain, otherwise `http`.
- Without the Gateway API CRDs, or without `--gateway`, the app still runs and
  instances with domains report `Ready=False` with reason
  `GatewayNotConfigured`. A missing Gateway gives `GatewayNotFound`, and a
  route the Gateway's controller rejects (`Accepted=False`) gives
  `RouteNotAccepted` with its message. The phase stays `Running`, since the
  app works inside the cluster.
- The operator checks for the Gateway API CRDs at startup, so it must be
  restarted after they are installed.
- The webhook receiver will be exposed the same way, with an HTTPRoute in the
  Helm chart.

## 18. Packaging

- The Helm chart lives in `chart/`. `make manifests` copies the generated
  CRDs into `chart/crds` and the generated ClusterRole into
  `chart/files/clusterrole.yaml`, which the chart renders, so neither can drift
  from the code.
- CRDs are in `chart/crds`, so Helm installs them once and never deletes
  them; uninstalling the chart does not delete anyone's projects. Upgrades
  apply them with `kubectl apply --server-side` first.
- The operator runs as non-root on a distroless image with a read-only root
  filesystem. Pull and webhook Secrets live in the release namespace, which is
  passed as `--operator-namespace`.
- `webhook.route.enabled` exposes `/hooks/github` through an HTTPRoute on
  `gateway.ref` (or explicit `parentRefs`); without it the receiver is only
  reachable inside the cluster.
- `LeaderElectionReleaseOnCancel` is on: the process exits right after the
  manager stops, so a replacement pod takes over at once instead of waiting
  for the lease to expire.
- `hack/e2e-kind.sh` (`make e2e`) creates or reuses a kind cluster, builds and
  loads the image, installs the Gateway API CRDs and a Gateway, installs the
  chart, deploys the podinfo sample, waits for every instance to be Running
  and checks the app's response. It installs no Gateway implementation, so
  routes are created but not served.

## 19. Documentation

- `docs/api.md` is generated from the CRDs by `hack/apidocs` (`make docs`, also
  run by `make manifests`), so field descriptions are the Go doc comments and
  validation is exactly what the API server enforces. A test fails when it is
  stale.
- The README is the quickstart, written as numbered steps from an empty
  cluster to a domain and a promotion, plus troubleshooting by condition
  reason.

## 20. Releases and CI

- A `v*` tag publishes the operator image as `ghcr.io/<repo>/operator`
  (`linux/amd64` and `linux/arm64`, tagged with the version, `sha-<commit>`
  and, for non-prereleases, `latest`) and the chart as
  `oci://ghcr.io/<repo>/charts/vyft`, both versioned from the tag, alongside
  the existing backend image. The chart's `appVersion` is the image tag it
  installs.
- The Dockerfile cross-compiles in a build stage on the build platform, so
  multi-platform builds need no emulation.
- CI sets up Go so the operator's Nx `lint`, `build` and `test` targets run
  under `nx affected`, and an `operator-e2e` job runs `make chart-lint` and
  `make e2e` on kind for every pull request.
