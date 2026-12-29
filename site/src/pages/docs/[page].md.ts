import { getCollection } from "astro:content";
import type { APIRoute } from "astro";
import { plain } from "../../docs";

export const getStaticPaths = async () =>
  (await getCollection("docs")).map((doc) => ({ params: { page: doc.id }, props: { doc } }));

export const GET: APIRoute = ({ props, site }) => new Response(plain(props.doc, site!));
