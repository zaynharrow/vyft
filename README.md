# Vyft

Open source platform for deploying apps. Connect a GitHub repo and Vyft deploys it to your own Kubernetes cluster.

> **Alpha.** Releases can break things between versions. Not for production yet.

[![CI](https://github.com/zaynharrow/vyft/actions/workflows/ci.yml/badge.svg)](https://github.com/zaynharrow/vyft/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zaynharrow/vyft?include_prereleases&sort=semver)](https://github.com/zaynharrow/vyft/releases)
[![License](https://img.shields.io/github/license/zaynharrow/vyft)](LICENSE)

## What it does

- Deploy apps from GitHub: Actions builds the image, a webhook triggers the rollout
- Run each service in staging, production or any other environment
- Promote by pinning production to the exact image staging runs
- Serve apps on custom domains through any Gateway API implementation
- Manage environment variables per project, environment and service, and wire services together
- Log in with single sign-on from any OpenID Connect provider; who can view, deploy or change each project and environment is Kubernetes RBAC
- Everything is plain Kubernetes, so it keeps running if Vyft is removed

## Getting started

Install on any Kubernetes 1.30+ cluster:

```bash
kubectl apply -f https://vyft.dev/install.yaml
```

Or with Helm, to configure it:

```bash
helm install vyft oci://ghcr.io/zaynharrow/charts/vyft --version <version> -n vyft --create-namespace   # e.g. 0.1.0-alpha.1
```

Log in to the UI as `admin` with the generated password:

```bash
kubectl -n vyft port-forward svc/vyft-ui 8080:8080
kubectl -n vyft get secret vyft-ui-auth -o jsonpath='{.data.password}' | base64 -d
```

See [vyft.dev/docs](https://vyft.dev/docs/getting-started/installation/) for options, single sign-on and granting access.

The core is a Kubernetes operator in [apps/operator](apps/operator): describe
projects, environments and services as Kubernetes resources, build with GitHub
Actions, and deploy on a GitHub webhook. Its
[README](apps/operator/README.md#quickstart-deploy-an-app-from-github) has a
quickstart.

## Docs

Guides and reference at [vyft.dev/docs](https://vyft.dev/docs).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache-2.0](LICENSE)
