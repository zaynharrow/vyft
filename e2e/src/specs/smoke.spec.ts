import { k8s, project, service, test } from "../lib/index.ts";

test("smoke: create project + service reconciles pod via operator", async ({
  page,
  slug,
}) => {
  const proj = await project.create(page, { slug, name: `smoke ${slug}` });
  await k8s.assert.namespace(proj);

  const svcName = await service.create(page, proj, {
    name: "web",
    repo: "stefanprodan/podinfo",
    image: "ghcr.io/stefanprodan/podinfo",
    tag: "6.7.1",
    port: 9898,
  });

  await k8s.assert.pod(proj, {
    service: svcName,
    imageContains: "ghcr.io/stefanprodan/podinfo",
  });
});
