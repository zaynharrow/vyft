---
title: Installation
description: Install Vyft on a Kubernetes cluster.
---

:::caution[Alpha]
Vyft is in alpha: releases can break things between versions. Not for production yet.
:::

You need a Kubernetes 1.30+ cluster and `kubectl`. Vyft installs into the `vyft` namespace: the operator, the web UI and the CRDs.

## With kubectl

The quickest way, with default settings:

```bash
kubectl apply -f https://vyft.dev/install.yaml
```

That is the newest release. To pin a version, use the `install.yaml` attached to a [GitHub release](https://github.com/zaynharrow/vyft/releases):

```bash
kubectl apply -f https://github.com/zaynharrow/vyft/releases/download/v<version>/install.yaml
```

## With Helm

Use Helm to configure the install, for example to serve app domains through your Gateway and expose the GitHub webhook. Helm skips pre-releases unless you name one, so pass the version of the newest [release](https://github.com/zaynharrow/vyft/releases) without the `v`, such as `0.1.0-alpha.1`:

```bash
helm install vyft oci://ghcr.io/zaynharrow/charts/vyft --version <version> \
  -n vyft --create-namespace \
  --set gateway.ref=<gateway-namespace>/<gateway-name> \
  --set webhook.route.enabled=true \
  --set webhook.route.hostnames='{hooks.example.com}'
```

All settings are listed in the chart's [values.yaml](https://github.com/zaynharrow/vyft/blob/main/apps/operator/chart/values.yaml).

## Open the UI

```bash
kubectl -n vyft port-forward svc/vyft-ui 8080:8080
```

Then visit [http://localhost:8080](http://localhost:8080) and log in as `admin`. The password is generated when Vyft starts for the first time:

```bash
kubectl -n vyft get secret vyft-ui-auth -o jsonpath='{.data.password}' | base64 -d
```

To change it, write a new one (at least 16 characters) into that Secret and restart the UI with `kubectl -n vyft rollout restart deploy/vyft-ui`.

To expose the UI on a domain, set `ui.route.enabled`, `ui.route.hostnames` and `ui.publicURL` (the `https://` address users reach it at).

## Single sign-on

The UI can log people in with any OpenID Connect provider: Keycloak, Authentik, Zitadel, Okta, Microsoft Entra ID, Google, or GitHub through [Dex](https://dexidp.io). Register a client at the provider with the redirect URL `<publicURL>/api/auth/oidc/callback`, store its secret, and enable it:

```bash
kubectl -n vyft create secret generic vyft-oidc --from-literal=client-secret=<client secret>
helm upgrade vyft oci://ghcr.io/zaynharrow/charts/vyft --version <version> -n vyft --reuse-values \
  --set ui.publicURL=https://vyft.example.com \
  --set ui.oidc.enabled=true \
  --set ui.oidc.issuerURL=https://keycloak.example.com/realms/acme \
  --set ui.oidc.clientID=vyft \
  --set ui.oidc.clientSecretRef.name=vyft-oidc
```

People log in as `oidc:<email>` with groups `oidc:<group>` from the `groups` claim. For Keycloak, add a "Group Membership" mapper to the client; for Entra ID, assign groups to the application. Set `ui.oidc.groupsClaim` if your provider uses another claim, and `ui.oidc.groupsFilter` to keep only some groups. The built-in admin can stay enabled for emergencies or be turned off with `ui.auth.admin.enabled=false`.

## Grant access

Access is Kubernetes RBAC. A new SSO user sees nothing until you give them one of Vyft's roles, `vyft-viewer`, `vyft-deployer`, `vyft-editor` or `vyft-admin`. In a project's namespace it covers the whole project:

```bash
kubectl -n acme create rolebinding alice --clusterrole=vyft-editor --user=oidc:alice@example.com
```

In an environment's namespace it covers only that environment, for example edit staging but only view production:

```bash
kubectl -n acme-staging create rolebinding devs --clusterrole=vyft-editor --group=oidc:developers
kubectl -n acme-production create rolebinding devs --clusterrole=vyft-viewer --group=oidc:developers
```

To grant a role across all projects, use `access.clusterBindings` in the chart. The same permissions apply to `kubectl`.

## Next steps

Follow the [operator quickstart](https://github.com/zaynharrow/vyft/tree/main/apps/operator#quickstart-deploy-an-app-from-github) to deploy an app from GitHub.
