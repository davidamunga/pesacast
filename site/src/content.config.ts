import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { z } from "astro/zod";

const page = z.object({ title: z.string(), description: z.string().max(200), intro: z.string() });

export const collections = {
  docs: defineCollection({ loader: glob({ pattern: "*.md", base: "src/content/docs" }), schema: page }),
  pages: defineCollection({ loader: glob({ pattern: "*.md", base: "src/content/pages" }), schema: page }),
};
