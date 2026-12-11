# Vyft

Open source platform for deploying apps. Connect a GitHub repo and Vyft deploys it to your own Kubernetes cluster.

> Early development. Things will change.

[![CI](https://github.com/zaynharrow/vyft/actions/workflows/ci.yml/badge.svg)](https://github.com/zaynharrow/vyft/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/zaynharrow/vyft)](LICENSE)

## What it does

- Deploy apps from GitHub: Actions builds the image, a webhook triggers the rollout
- Run each service in staging, production or any other environment
- Promote by pinning production to the exact image staging runs
- Serve apps on custom domains through any Gateway API implementation
- Manage environment variables per project, environment and service, and wire services together
- Everything is plain Kubernetes, so it keeps running if Vyft is removed

## Getting started

Install on any Kubernetes 1.30+ cluster:

```bash
kubectl apply -f https://vyft.dev/install.yaml
```

Or with Helm, to configure it:

```bash
helm install vyft oci://ghcr.io/zaynharrow/charts/vyft -n vyft --create-namespace
```

See [vyft.dev/docs](https://vyft.dev/docs/getting-started/installation/) for options.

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
