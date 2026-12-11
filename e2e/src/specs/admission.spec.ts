import { api, expect, k8s, test } from "../lib/index.ts";

test("environments and services only live in project namespaces", async () => {
  await expect(
    k8s.vyft.createObject("default", "environments", {
      apiVersion: "vyft.dev/v1alpha1",
      kind: "Environment",
      metadata: { name: "sneaky", namespace: "default" },
    }),
  ).rejects.toThrow(/must be created in a Vyft project namespace/);
});

test("only the operator can mark a namespace as a Vyft namespace", async () => {
  const name = `e2e-fake-${Math.random().toString(36).slice(2, 7)}`;
  await expect(
    k8s.core().createNamespace({
      body: { metadata: { name, labels: { "vyft.dev/project": name, "app.kubernetes.io/managed-by": "vyft-operator" } } },
    }),
  ).rejects.toThrow(/only the Vyft operator may set/);
});

test("a project never takes over an existing namespace", async ({ request }) => {
  const name = `e2e-taken-${Math.random().toString(36).slice(2, 7)}`;
  await k8s.core().createNamespace({ body: { metadata: { name } } });
  try {
    // The UI refuses up front.
    expect((await request.post("/api/projects", { data: { name } })).status()).toBe(409);

    // Created directly, the Project reports the conflict and leaves the namespace alone.
    await k8s.vyft.createClusterObject("projects", {
      apiVersion: "vyft.dev/v1alpha1",
      kind: "Project",
      metadata: { name },
    });
    await expect
      .poll(
        async () => {
          const p = await k8s.vyft.getClusterObject<{ status?: { conditions?: k8s.vyft.Condition[] } }>("projects", name);
          return p.status?.conditions?.find((c) => c.type === "Ready")?.reason;
        },
        { timeout: 30_000 },
      )
      .toBe("NamespaceConflict");
    const ns = await k8s.core().readNamespace({ name });
    expect(ns.metadata?.labels?.["vyft.dev/project"]).toBeUndefined();
    expect(ns.metadata?.ownerReferences ?? []).toHaveLength(0);
  } finally {
    await k8s.vyft.deleteClusterObject("projects", name).catch(() => {});
    await k8s.core().deleteNamespace({ name }).catch(() => {});
  }
});

test("deleting a project removes its namespaces", async ({ request, slug }) => {
  await api.createProject(request, slug);
  await k8s.rbac.waitForNamespace(`${slug}-production`);
  await api.deleteProject(request, slug);
  for (const name of [slug, `${slug}-production`]) {
    await expect
      .poll(
        async () => {
          try {
            await k8s.core().readNamespace({ name });
            return "present";
          } catch {
            return "gone";
          }
        },
        { timeout: 120_000, intervals: [1_000, 2_000, 5_000] },
      )
      .toBe("gone");
  }
});
