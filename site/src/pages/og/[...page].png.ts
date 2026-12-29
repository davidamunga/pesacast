import { getCollection } from "astro:content";
import type { APIRoute } from "astro";
import { picture } from "../../picture";

export const getStaticPaths = async () => [
  ...(await getCollection("docs")).map(({ id, data }) => ({ params: { page: `docs/${id}` }, props: { where: "Docs", data } })),
  ...(await getCollection("pages")).map(({ id, data }) => ({ params: { page: id }, props: { where: "", data } })),
];

export const GET: APIRoute = async ({ props: { where, data } }) =>
  new Response(new Uint8Array(await picture(where, data.title, data.intro.replaceAll("'", "’"))));
