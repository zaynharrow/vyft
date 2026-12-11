import { type APIRequestContext, expect } from "@playwright/test";

export interface CreateEnvironmentArgs {
  project: string;
  name: string;
}

export interface CreateServiceArgs {
  project: string;
  name: string;
  image?: string;
  tag?: string;
  port?: number;
}

export async function createProject(request: APIRequestContext, slug: string): Promise<void> {
  const res = await request.post("/api/projects", { data: { name: slug, displayName: slug } });
  expect(res.status(), await res.text()).toBe(201);
}

export async function deleteProject(request: APIRequestContext, slug: string): Promise<void> {
  await request.delete(`/api/projects/${slug}`);
}

export async function createEnvironment(request: APIRequestContext, input: CreateEnvironmentArgs): Promise<void> {
  const res = await request.post(`/api/projects/${input.project}/environments`, { data: { name: input.name } });
  expect(res.status(), await res.text()).toBe(201);
}

/** Creates a podinfo Service. */
export async function createService(request: APIRequestContext, input: CreateServiceArgs): Promise<void> {
  const res = await request.post(`/api/projects/${input.project}/services`, {
    data: {
      name: input.name,
      port: input.port ?? 9898,
      source: {
        config: {
          repo: "stefanprodan/podinfo",
          image: input.image ?? "ghcr.io/stefanprodan/podinfo",
          tag: input.tag ?? "6.7.1",
        },
      },
    },
  });
  expect(res.status(), await res.text()).toBe(201);
}
