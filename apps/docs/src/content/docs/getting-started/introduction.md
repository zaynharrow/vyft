---
title: Introduction
description: What Vyft is.
---

:::caution[Alpha]
Vyft is in alpha: releases can break things between versions. Not for production yet.
:::

Vyft is an open source platform for deploying apps on Kubernetes. Describe a project with four resources in `vyft.dev/v1alpha1` and get running, reachable apps. GitHub Actions builds the image; a GitHub webhook tells Vyft to deploy it.

| Kind | Lives in | What it is |
|------|----------|------------|
| `Project` | the cluster | Groups Environments and Services; variables for all of them. Gets the namespace `acme` |
| `Environment` | `acme` | A copy of the project, such as `staging`; gets the namespace `acme-staging` |
| `Service` | `acme` | An app, defined once per project: where its image comes from, its port and defaults |
| `ServiceInstance` | `acme-staging` | A Service in one Environment: the image it runs, replicas, env and domains |

Everything Vyft creates is plain Kubernetes (namespaces, Deployments, Services, Gateway API HTTPRoutes), so you can inspect it with `kubectl` and keep it if Vyft is removed. Access works the same way: who can see, deploy or change a project is Kubernetes RBAC, granted with RoleBindings in the project's or an environment's namespace, for the web UI and `kubectl` alike.

To get started, see [Installation](/docs/getting-started/installation/).
