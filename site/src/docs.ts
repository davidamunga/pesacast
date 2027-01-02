import { getCollection, type CollectionEntry } from "astro:content";
import { APK } from "./links";

/** The docs menu, in reading order. Each name is a file in src/content/docs. */
const groups: [string, string[]][] = [
  ["Start here", ["index", "choose", "daraja", "try-it"]],
  ["Set up", ["phone", "phone-usb", "desktop", "server", "server-care", "server-staff", "server-alerts", "server-other", "cloudflare-tunnel", "server-database"]],
  ["Build", ["webhook", "from-the-phone", "setup-link", "api", "api-reference", "ai-assistant", "go-live"]],
  ["Help", ["troubleshooting"]],
];

export type Doc = CollectionEntry<"docs">;
export const address = (id: string) => (id === "index" ? "/docs/" : `/docs/${id}`);

export async function menu() {
  const all = new Map((await getCollection("docs")).map((d) => [d.id, d]));
  const found = groups.map(([name, ids]) => ({
    name,
    pages: ids.map((id) => {
      const doc = all.get(id);
      if (!doc) throw new Error(`the docs menu has ${id}, but there is no src/content/docs/${id}.md`);
      all.delete(id);
      return doc;
    }),
  }));
  if (all.size) throw new Error(`not in the docs menu: ${[...all.keys()].join(", ")}`);
  return found;
}

/** The buttons under the intro, with full addresses. */
export const buttons = (doc: Doc) =>
  (doc.data.buttons ?? []).map(([words, to]) => [words, to === "apk" ? APK : to] as const);

/** The page as plain Markdown, for assistants: full links, no pictures, and no notes to our own build. */
export function plain(doc: Doc, site: URL) {
  const body = doc
    .body!.replace(/^(```\w+) .*$/gm, "$1")
    .replace(/^!\[.*\n+/gm, "")
    .replace(/<a id="[^"]*"><\/a>\n*/g, "")
    .replace(/\]\((\/docs\/[a-z-]+)(#[a-z0-9-]+)?\)/g, (_, path, part) => `](${new URL(path, site).href}.md${part ?? ""})`)
    .replace(/\]\((\/[^)]*)\)/g, (_, path) => `](${new URL(path, site).href})`);
  const links = buttons(doc).map(([words, to]) => `[${words}](${new URL(to, site).href})\n\n`).join("");
  return `# ${doc.data.title}\n\n${doc.data.intro}\n\n${links}${body.trim()}\n`;
}

export const SPECS = [
  ["The webhook's body", "https://raw.githubusercontent.com/davidamunga/pesacast/main/docs/webhook-payload.schema.json", "JSON Schema"],
  ["The webhook you build", "https://raw.githubusercontent.com/davidamunga/pesacast/main/docs/openapi/pesacast-webhook.yaml", "OpenAPI: headers, and what each answer does"],
  ["The server's API", "https://raw.githubusercontent.com/davidamunga/pesacast/main/docs/openapi/pesacast-server.yaml", "OpenAPI. Build only on the paths under /v1"],
];
