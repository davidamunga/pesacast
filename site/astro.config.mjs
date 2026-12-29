// The PesaCast website: static pages, built by Astro. The Content-Security-Policy in public/_headers
// allows only our own files, so nothing may end up inline: no styles, scripts or data: files.
import { unified } from "@astrojs/markdown-remark";
import { defineConfig } from "astro/config";
import { docs } from "./src/markdown.mjs";

export default defineConfig({
  // Canonical links, the sitemap, link previews and llms.txt need the full address.
  site: process.env.SITE_URL || "https://pesacast.com",
  trailingSlash: "ignore",
  build: { format: "preserve", inlineStylesheets: "never", assets: "assets" },
  markdown: {
    syntaxHighlight: false, // it writes inline styles
    processor: unified({ rehypePlugins: [docs] }),
  },
  vite: { build: { assetsInlineLimit: 0 } },
});
