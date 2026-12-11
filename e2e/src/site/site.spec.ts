import { expect, test } from "@playwright/test";

test("every internal link on the marketing site and docs resolves", async ({
  page,
  baseURL,
}) => {
  const origin = new URL(baseURL ?? "").origin;
  const failures: string[] = [];
  page.on("pageerror", (err) => failures.push(`${page.url()}: ${err.message}`));

  const seen = new Set<string>();
  const queue = ["/", "/docs/"];
  while (queue.length > 0) {
    const path = queue.shift() ?? "/";
    if (seen.has(path)) continue;
    seen.add(path);

    const res = await page.goto(path);
    if (!res || res.status() >= 400) {
      failures.push(`${res?.status()} ${path}`);
      continue;
    }
    const hrefs = await page.$$eval("a[href]", (links) =>
      links.map((a) => a.getAttribute("href") ?? ""),
    );
    for (const href of hrefs) {
      if (!href || href.startsWith("#") || href.startsWith("mailto:")) continue;
      const url = new URL(href, `${origin}${path}`);
      if (url.origin !== origin || /\.\w+$/.test(url.pathname)) continue;
      if (!seen.has(url.pathname)) queue.push(url.pathname);
    }
  }

  expect(failures).toEqual([]);
  expect(seen).toContain("/docs/getting-started/installation/");
});

test("the header Get started link opens the install docs", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Get started" }).first().click();
  await expect(page).toHaveURL(/\/docs\/getting-started\/installation\/$/);
  await expect(page.getByRole("heading", { name: "Installation" })).toBeVisible();
});

test("the docs Docs nav link points at the docs root", async ({ page }) => {
  await page.goto("/docs/getting-started/introduction/");
  await expect(page.getByRole("link", { name: "Docs", exact: true }).first()).toHaveAttribute(
    "href",
    "/docs/",
  );
});

test("install.yaml installs the vyft namespace, operator and UI", async ({
  request,
}) => {
  const res = await request.get("/install.yaml");
  expect(res.status()).toBe(200);
  const manifest = await res.text();
  expect(manifest).toMatch(/kind: Namespace\nmetadata:\n {2}name: vyft\n/);
  expect(manifest).toContain("kind: CustomResourceDefinition");
  expect(manifest).toMatch(/image: "ghcr\.io\/[^/]+\/vyft\/operator:/);
  expect(manifest).toMatch(/image: "ghcr\.io\/[^/]+\/vyft\/backend:/);
});

test("the homepage has no horizontal scroll on a phone", async ({ browser }) => {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  await page.goto("/");
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
  await page.close();
});

test("the homepage and docs say Vyft is in alpha", async ({ page }) => {
  await page.goto("/");
  const notice = page.getByTestId("alpha-notice");
  await expect(notice).toContainText("Alpha");
  await expect(notice).toHaveAttribute("href", "https://github.com/zaynharrow/vyft/releases");

  await page.goto("/docs/getting-started/installation/");
  await expect(page.locator("aside").filter({ hasText: "Vyft is in alpha" })).toBeVisible();
});
