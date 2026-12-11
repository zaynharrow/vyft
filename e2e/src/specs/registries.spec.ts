import { k8s, registry, test } from "../lib/index.ts";

test("custom registry: UI CRUD creates dockerconfigjson secret in operator namespace", async ({
  page,
}) => {
  const name = `e2e-${Math.random().toString(36).slice(2, 6)}`;

  await registry.create(page, {
    preset: "custom",
    name,
    url: "registry.example.com",
    username: "tester",
    password: "secret",
  });
  await registry.assert.exists(page, name);
  await k8s.assert.registrySecret({ name });

  await registry.remove(page, name);
  await registry.assert.missing(page, name);
});
