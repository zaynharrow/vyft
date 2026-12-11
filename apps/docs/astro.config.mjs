// @ts-check

import { satteri } from "@astrojs/markdown-satteri";
import starlight from "@astrojs/starlight";
import { release } from "@vyft/ui/release";
import { defineConfig } from "astro/config";
import starlightThemeBlack from "starlight-theme-black";
import { releasePlugin } from "./src/plugins/release.ts";

// https://astro.build/config
export default defineConfig({
  site: "https://vyft.dev",
  base: "/docs",
  markdown: {
    // Fills in <version> and drops pre-release notices once stable.
    processor: satteri({
      mdastPlugins: [releasePlugin.plugin(release.current())],
    }),
  },
  integrations: [
    starlight({
      title: "Vyft",
      logo: {
        dark: "./src/assets/logo-dark.svg",
        light: "./src/assets/logo-light.svg",
      },
      plugins: [
        starlightThemeBlack({
          navLinks: [{ label: "Docs", link: "/" }],
        }),
      ],
      social: [
        {
          icon: "github",
          label: "GitHub",
          href: "https://github.com/zaynharrow/vyft",
        },
      ],
      sidebar: [
        {
          label: "Getting Started",
          items: [
            { label: "Introduction", slug: "getting-started/introduction" },
            { label: "Installation", slug: "getting-started/installation" },
          ],
        },
      ],
    }),
  ],
});
