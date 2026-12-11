import { expect, type Page } from "@playwright/test";

import type { ProjectHandle } from "../types.ts";

export interface CreateServiceArgs {
  name: string;
  repo: string;
  image: string;
  tag?: string;
  port: number;
}

export async function create(
  page: Page,
  project: ProjectHandle,
  input: CreateServiceArgs,
): Promise<string> {
  await page.getByTestId("service.canvas.add").click();
  await page.getByTestId("service-name-input").fill(input.name);
  await page.getByTestId("service-repo-input").fill(input.repo);
  await page.getByTestId("service-image-input").fill(input.image);
  if (input.tag) {
    await page.getByTestId("service-tag-input").fill(input.tag);
  }
  await page.getByTestId("service-port-input").fill(String(input.port));

  const createResponse = page.waitForResponse(
    (r) =>
      r.url().endsWith(`/api/projects/${project.slug}/services`) &&
      r.request().method() === "POST" &&
      r.status() === 201,
  );
  await page.getByTestId("service-create-submit").click();
  await createResponse;

  const fullName = input.name.startsWith(`${project.slug}-`)
    ? input.name
    : `${project.slug}-${input.name}`;

  await expect(
    page.locator(`[data-testid="service.node"][data-name="${fullName}"]`),
  ).toBeVisible({ timeout: 30_000 });

  return fullName;
}
