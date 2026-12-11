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
- **Secrets** referenced by Services live in the Project's namespace; shared
  registry Secrets live in the operator's namespace (1).
- **Namespaced model**: Environments and Services live in their Project's
  namespace with short names, instead of being cluster-scoped with
  `<project>-` prefixes and `spec.project` (4, 21).
- **Access** is Kubernetes RBAC with four Vyft ClusterRoles (23).

## 1. Where the Secrets a Service uses live

A Service lives in its Project's namespace, and so do the Secrets it names:

- **Webhook secret**: `trigger.config.secretRef`, in the Project's namespace.
- **Pull secret**: `source.config.pullSecret` names a
  `kubernetes.io/dockerconfigjson` Secret. With `scope: Project` (the default)
  it is in the Project's namespace; with `scope: Cluster` it is a shared
  Secret in the operator's namespace, usable only by the Projects listed in
  its `vyft.dev/projects` annotation (unset or `*` means every Project). The
  operator uses it to resolve tags and copies it into each Environment's
  namespace so pods can pull. A Secret of the wrong type reports
  `PullSecretInvalid`; a shared Secret that does not allow the Project reports
  `PullSecretNotAllowed`.
- **`secretRef` in `env`**: resolved in the Environment's namespace, so each
  Environment can hold its own value under the same name.

Shared registries are for credentials an admin hands to many Projects. Editors
of a Project can read Secrets in its Environment namespaces, including the
copied pull secret, so prefer read-only pull tokens.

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

## 4. Names and namespaces

Project, Environment and Service names must match
`^[a-z]([-a-z0-9]*[a-z0-9])?$`, because they become namespace and core Service
names, which must start with a letter.

- A Project owns the namespace with its name. `default`, `kube`, `vyft` and
  `kube-*` are rejected, since they are system namespaces. Project names are
  at most 61 characters.
- An Environment lives in its Project's namespace and owns the namespace
  `<project>-<environment>`. The project and environment names together must
  fit in 63 characters; a ValidatingAdmissionPolicy enforces it, since CRD
  validation cannot see the namespace.
- A Service lives in its Project's namespace and its instances are named
  after it, so names are short: `web`, not `shop-web`.

Two Projects can still want the same namespace: project `acme-prod` and
environment `prod` of project `acme` both map to `acme-prod`. Whichever comes
second is refused with `NamespaceConflict` and never adopts the namespace (21),
and the UI backend checks before creating either and answers 409.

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

- **Objects it creates** (Namespace, Secret, Deployment, Service, HTTPRoute,
  RoleBinding) are written with typed server-side apply or create/update,
  field manager `vyft-operator`, and a controller owner reference where the
  owner is in the same namespace or both are cluster-scoped (21).
- **Status** is written with server-side apply on the status subresource,
  using an unstructured apply built from the typed status. Fields the operator
  stops setting are removed. Generated apply configurations are not used
  because controller-gen's `applyconfiguration` generator fails on Windows
  paths; this can be revisited.
- **Project, Environment and Service metadata** (finalizers, owner references
  to the Project) is changed with a merge patch with optimistic locking. Server-side apply is
  avoided here because applying to an object that was just deleted would try
  to create it.

## 10. Project and Environment namespaces

- A Project's namespace gets the `vyft.dev/project` label and a controller
  owner reference to the Project (both are cluster-scoped).
- An Environment's namespace gets the `vyft.dev/project` and
  `vyft.dev/environment` labels and the `vyft.dev/owner-uid` annotation with
  the Environment's UID (21).
- The `vyft.dev/namespace` finalizer deletes the namespace and is removed only
  once it is fully gone, so a recreated Project or Environment never adopts a
  terminating namespace.
- A namespace that exists without matching ownership is never modified or
  deleted; the Project or Environment reports `NamespaceConflict`.
- Deleting a Project deletes its namespace, which deletes its Environments and
  Services, and then any Environment namespace still labelled with the
  Project, before the Project goes away.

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
- **Pull secret missing, of the wrong type, or not allowed for the Project**:
  phase `Pending`, reason `PullSecretNotFound`, `PullSecretInvalid` or
  `PullSecretNotAllowed`; retried every 30 seconds, since user Secrets are not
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
Service's tag. Instances carry the `vyft.dev/project`, `vyft.dev/environment`
and `vyft.dev/service` labels; the ServiceInstance controller keeps them in
sync, including on instances created by hand. Deleting a Service deletes its
instances through the `vyft.dev/instances` finalizer (21). Existing instances
are never changed. A deleted instance is recreated, because every Environment
of the project gets one.

ServiceInstance has the short name `si` (`kubectl get si -A`).

## 16. Webhook receiver

- Served by the operator binary on `--webhook-bind-address` (default `:9000`)
  at `/hooks/github`, on every replica, not only the leader. It only writes
  idempotent annotations, so replicas can share traffic.
- The repository in the unverified body only selects which Services' secrets
  to try; each Service's secret is read from its own Project's namespace, and
  only that Project's instances are requested (by labels, so two Projects
  with a Service of the same name never affect each other). A request is accepted if any matching Service's secret signed it,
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
  filesystem. Shared registry Secrets live in the release namespace, which is
  passed as `--operator-namespace`.
- `make manifests` also copies the admission policies in `config/policy` into
  `chart/files/policy`, which the chart installs (22).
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

## 21. Ownership across namespaces

Kubernetes does not allow an owner reference from a namespaced object to a
cluster-scoped one, or across namespaces, so:

- **Environment to its namespace and variables Secret**: labels plus the
  `vyft.dev/owner-uid` annotation; the Secret dies with the namespace.
- **Service to its ServiceInstances**: labels plus the `vyft.dev/instances`
  finalizer, which deletes the instances before the Service goes.
- **Project to its namespace, Environments and Services**: owner references,
  which are allowed (cluster-scoped owner).

Lookups go through namespace labels, not names: an instance finds its
Environment and Service from its namespace's labels.

## 22. Admission policies

Rules CRD validation cannot express ship as ValidatingAdmissionPolicies
(Kubernetes 1.30+):

- Environments and Services may only be created in a Vyft project namespace.
- `<project>-<environment>` must fit in 63 characters.
- ServiceInstances may only be created in a Vyft environment namespace.
- Only the operator's ServiceAccount may set or change the `vyft.dev/project`
  and `vyft.dev/environment` labels or the owner UID annotation on namespaces,
  so nobody can make an arbitrary namespace look like a Vyft one. This one is
  a chart template, since it names the ServiceAccount.

## 23. Access model

Kubernetes RBAC is the only authorization. The chart ships four
ClusterRoles, each including the one before:

- `vyft-viewer`: read Vyft resources, pods, logs and events.
- `vyft-deployer`: plus deploy, promote and scale, through the virtual
  subresources `serviceinstances/deploy` and `serviceinstances/scale` (verb
  `update`). Kubernetes does not serve them, but RBAC can grant them, which
  separates deploying from editing.
- `vyft-editor`: plus edit Environments, Services, instances, the Project and
  Secrets.
- `vyft-admin`: plus create and delete Projects and manage RoleBindings.

A RoleBinding to one of them in a Project's namespace grants it for the whole
Project: the operator copies such bindings into every Environment namespace
(labelled `vyft.dev/propagated`, named `vyft-project-<source>`), recreating
them when the role changes and deleting them with the source. It never
overwrites a binding it does not manage; it emits a `PropagationConflict`
event instead. A RoleBinding in an Environment's namespace grants the role
there only. Project-level actions (rename, delete) are checked in the
Project's namespace, which RBAC allows for cluster-scoped resources.

The operator holds `bind` on exactly these roles (and `vyft-ui-namespace`), not
their permissions, so it can only hand out what they contain, and people
still pass Kubernetes' own escalation checks when they create the source
binding.

## 24. The UI backend's permissions

The UI backend authorizes every request for the logged-in identity with a
SubjectAccessReview, then acts with its own ServiceAccount. That account can:

- read and write Vyft resources and read namespaces cluster-wide, and create
  SubjectAccessReviews;
- manage Secrets in the release namespace (its login and session Secrets and
  shared registries);
- in each Project and Environment namespace only, manage Secrets and read
  pods, logs and events, through the `vyft-ui` RoleBinding to the
  `vyft-ui-namespace` ClusterRole that the operator creates there
  (`--ui-service-account`).

It cannot read Secrets anywhere else or write RBAC.

## 25. Login

The UI backend logs people in with a built-in admin, whose password is
generated on first start into the Secret `<release>-ui-auth`, or with any
OpenID Connect provider (Authorization Code with PKCE). Sessions are AES-GCM
encrypted cookies (HttpOnly, SameSite=Lax, Secure over HTTPS), sealed with
keys in `<release>-ui-session`; changing the admin password ends admin
sessions. Cross-origin requests that change state are rejected. OIDC
usernames and groups are prefixed (`oidc:` by default; never `system:`), so
they cannot match Kubernetes' built-in identities. The admin is user
`vyft:admin` in group `vyft:admins`, bound to `vyft-admin` by the chart.
