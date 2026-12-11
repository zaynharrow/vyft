---
title: Installation
description: Install Vyft on a Kubernetes cluster.
---

You need a Kubernetes 1.30+ cluster and `kubectl`. Vyft installs into the `vyft` namespace: the operator, the web UI and the CRDs.

## With kubectl

The quickest way, with default settings:

```bash
kubectl apply -f https://vyft.dev/install.yaml
```

That is the latest release. To pin a version, use the `install.yaml` attached to a [GitHub release](https://github.com/zaynharrow/vyft/releases):

```bash
kubectl apply -f https://github.com/zaynharrow/vyft/releases/download/v<version>/install.yaml
```

## With Helm

Use Helm to configure the install, for example to serve app domains through your Gateway and expose the GitHub webhook:

```bash
helm install vyft oci://ghcr.io/zaynharrow/charts/vyft \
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

Then visit [http://localhost:8080](http://localhost:8080). The default login is `admin` / `admin`; set `ui.auth.password` with Helm to change it. To expose the UI on a domain, set `ui.route.enabled`, `ui.route.hostnames` and `ui.auth.password`.

## Next steps

Follow the [operator quickstart](https://github.com/zaynharrow/vyft/tree/main/apps/operator#quickstart-deploy-an-app-from-github) to deploy an app from GitHub.
