---
title: Introduction
description: What Vyft is.
---

Vyft is an open source platform for deploying apps on Kubernetes. Describe a project with four resources in `vyft.dev/v1alpha1` and get running, reachable apps. GitHub Actions builds the image; a GitHub webhook tells Vyft to deploy it.

| Kind | Scope | What it is |
|------|-------|------------|
| `Project` | Cluster | Groups Environments and Services; variables for all of them |
| `Environment` | Cluster | A copy of the project, such as `acme-staging`; gets a namespace with the same name |
| `Service` | Cluster | An app, defined once per project: where its image comes from, its port and defaults |
| `ServiceInstance` | Namespaced | A Service in one Environment: the image it runs, replicas, env and domains |

Everything Vyft creates is plain Kubernetes (namespaces, Deployments, Services, Gateway API HTTPRoutes), so you can inspect it with `kubectl` and keep it if Vyft is removed.

To get started, see [Installation](/docs/getting-started/installation/).
