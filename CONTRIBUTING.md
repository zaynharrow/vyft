# Contributing to Vyft

Thank you for your interest in contributing. This document provides guidelines for contributing to the project.

## Prerequisites

- [Node.js](https://nodejs.org/) 24+
- [pnpm](https://pnpm.io/) 10+
- [Go](https://go.dev/), [Docker](https://www.docker.com/), [kubectl](https://kubernetes.io/docs/tasks/tools/) and [Helm](https://helm.sh/) (with [mise](https://mise.jdx.dev/), `mise install` pins Helm from `mise.toml`)
- [kind](https://kind.sigs.k8s.io/) is optional; the scripts fall back to `go run`

## Development Setup

```bash
pnpm install
pnpm dev
```

`pnpm dev` starts a local kind cluster with the operator on first run, then runs the backend and web app on your machine against it. The cluster's kubeconfig is written to `.kube/config`, so your own kubeconfig is never touched.

## Commands

| Command | Description |
|---------|-------------|
| `pnpm build` | Build all packages |
| `pnpm test` | Run Nx `test` targets across packages (Playwright uses the separate `e2e` target) |
| `pnpm test:e2e` | Run Playwright (`nx run @vyft/e2e:e2e`) |
| `pnpm lint` | Run ESLint (web) and golangci-lint (operator) |
| `pnpm dev:all` | Also run the docs and marketing sites |
| `pnpm cluster:up` | Start the kind cluster without installing Vyft |
| `pnpm cluster:ensure` | Start the cluster and install Vyft only if it is missing (runs before `pnpm dev`) |
| `pnpm cluster:deploy` | Rebuild the operator and install it on the cluster |
| `pnpm cluster:deploy:ui` | Same, plus the web UI in the cluster |
| `pnpm cluster:down` | Delete the cluster |
| `pnpm cluster:reset` | Delete and redeploy the cluster |

`pnpm test:e2e` starts the web app on port 3000 via Playwright’s `webServer` (or reuses one already listening). `pnpm dev` for `web` also uses port 3000 (`vite.config.ts`).

## Code Style

Formatting uses [Biome](https://biomejs.dev/), applied on save with the Biome extension. Run `pnpm lint` before committing.

## Commit Messages

We use [Conventional Commits](https://www.conventionalcommits.org/) for versioning and changelog generation. Use prefixes such as `feat:`, `fix:`, `docs:`, `chore:`, etc.

## Releasing

Run the **Release** workflow from the Actions tab. [Nx Release](https://nx.dev/features/manage-releases) reads the commits since the last `v*` tag, bumps the version, updates `CHANGELOG.md`, tags the release commit and creates the GitHub release. The workflow then publishes the images, the Helm chart and `install.yaml`, and refreshes vyft.dev.

`feat` and `fix` commits bump the patch version and breaking changes (`feat!:` or a `BREAKING CHANGE:` footer) bump the minor while the version is below 1.0; after that, standard semver applies. Pick a bump in the workflow to override it. Preview a release locally with `pnpm nx release --skip-publish --dry-run`.

## Pull Request Process

1. Fork the repository and create a branch from `main`
2. Make your changes and ensure `pnpm lint` and `pnpm test` pass (run `pnpm test:e2e` when you change flows covered there)
3. Open a pull request with a clear description of the change
4. Address any review feedback

## Code of Conduct

This project adheres to the [Contributor Covenant Code of Conduct](CODE_OF_CONDUCT.md). By participating, you agree to uphold its standards.
