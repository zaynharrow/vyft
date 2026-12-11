import { expect, type Page } from "@playwright/test";

import { namespaceFor } from "../k8s/client.ts";
import type { ProjectHandle } from "../types.ts";

export interface CreateProjectArgs {
  slug: string;
  name?: string;
}

export async function create(
  page: Page,
  input: CreateProjectArgs,
): Promise<ProjectHandle> {
  const name = input.name ?? input.slug;
  await page.goto("/");
  await page.getByTestId("project-create-button").first().click();
  await page.getByTestId("project-name-input").fill(name);
  await page.getByTestId("project-slug-input").fill(input.slug);

  const createResponse = page.waitForResponse(
    (r) =>
      r.url().endsWith("/api/projects") &&
      r.request().method() === "POST" &&
      r.status() === 201,
  );
  await page.getByTestId("project-create-submit").click();
  await createResponse;

  await page.goto(`/projects/${input.slug}`);
  await expect(page).toHaveURL(new RegExp(`/projects/${input.slug}`));

  return {
    slug: input.slug,
    name,
    namespace: namespaceFor(input.slug),
  };
}

export async function remove(page: Page, slug: string): Promise<void> {
  const res = await page.goto(`/projects/${slug}/settings`, {
    waitUntil: "domcontentloaded",
  });
  if (res && res.status() === 404) return;

  const trigger = page.getByRole("button", { name: "Delete project" });
  if ((await trigger.count()) === 0) return;
  await trigger.click();

  const dialog = page.getByRole("alertdialog");
  await expect(dialog).toBeVisible();
  await dialog.getByPlaceholder(slug).fill(slug);
  await dialog.getByRole("button", { name: "Delete project" }).click();

  await page.waitForURL(/\/(?:projects)?$/, { timeout: 30_000 });
}
