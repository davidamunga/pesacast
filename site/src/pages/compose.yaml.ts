import type { APIRoute } from "astro";
import { readFileSync } from "node:fs";

// The guide has people download it from here, because the address is short. There is one file.
export const GET: APIRoute = () => new Response(readFileSync("../server/deploy/compose.yaml", "utf8"));
