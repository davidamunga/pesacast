import type { APIRoute } from "astro";
import { readFileSync } from "node:fs";

// The guide has people download these from here, because the addresses are short.
export const getStaticPaths = () => ["compose", "compose.small", "compose.tunnel", "compose.proxy"].map((compose) => ({ params: { compose } }));

export const GET: APIRoute = ({ params }) => new Response(readFileSync(`../server/deploy/${params.compose}.yaml`, "utf8"));
