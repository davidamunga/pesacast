import { getCollection } from "astro:content";
import type { APIRoute } from "astro";
import { address } from "../docs";

export const GET: APIRoute = async ({ site }) => {
  const paths = ["/", "/phones", "/security", ...(await getCollection("docs")).map((d) => address(d.id))];
  const urls = paths.map((p) => `  <url><loc>${new URL(p, site).href}</loc></url>`).join("\n");
  return new Response(`<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls}\n</urlset>\n`);
};
