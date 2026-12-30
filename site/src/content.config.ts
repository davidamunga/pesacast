import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { z } from "astro/zod";

const page = z.object({
  title: z.string(),
  /** The title in search results and on the browser tab: the words people search for. Google cuts long ones. */
  search: z.string().max(49),
  description: z.string().max(200),
  intro: z.string(),
  /** Buttons under the intro, each with its words and address. The address `apk` is the current Android app. */
  buttons: z.array(z.tuple([z.string(), z.string()])).optional(),
});

export const collections = {
  docs: defineCollection({ loader: glob({ pattern: "*.md", base: "src/content/docs" }), schema: page }),
  pages: defineCollection({ loader: glob({ pattern: "*.md", base: "src/content/pages" }), schema: page }),
};
