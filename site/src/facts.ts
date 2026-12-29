import { RELEASES, REPO } from "./links";

// Structured data (schema.org) for search engines. Only what the pages themselves say: no ratings or
// reviews, because there are none.

const MIT = `${REPO}/blob/main/LICENSE`;
const author = { "@type": "Person", name: "David Amunga", url: "https://github.com/davidamunga" };

export const home = (site: URL, description: string) => [
  { "@type": "WebSite", "@id": `${site.href}#site`, url: site.href, name: "PesaCast", inLanguage: "en" },
  {
    "@type": "SoftwareApplication",
    "@id": `${site.href}#app`,
    name: "PesaCast",
    description,
    url: site.href,
    image: new URL("/og.png", site).href,
    applicationCategory: "BusinessApplication",
    operatingSystem: "Android 8.0 or newer",
    downloadUrl: `${RELEASES}/latest`,
    isAccessibleForFree: true,
    offers: { "@type": "Offer", price: 0, priceCurrency: "KES" },
    license: MIT,
    author,
  },
];

/** Where a page is: each step has a name and a path. */
export const trail = (site: URL, steps: [string, string][]) => ({
  "@type": "BreadcrumbList",
  itemListElement: [["PesaCast", "/"], ...steps].map(([name, path], i) => ({
    "@type": "ListItem",
    position: i + 1,
    name,
    item: new URL(path!, site).href,
  })),
});

export const article = (site: URL, path: string, title: string, description: string, image: string) => ({
  "@type": "TechArticle",
  headline: title,
  description,
  url: new URL(path, site).href,
  image: new URL(image, site).href,
  inLanguage: "en",
  isPartOf: { "@id": `${site.href}#site` },
  about: { "@id": `${site.href}#app` },
  author,
});
