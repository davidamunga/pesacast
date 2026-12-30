import type { APIRoute } from "astro";
import { menu, SPECS } from "../docs";

/** For AI assistants: what PesaCast is, the rules that matter, and every page as plain text. */
export const GET: APIRoute = async ({ site }) => {
  const link = (title: string, url: string, about: string) => `- [${title}](${url}): ${about}`;
  const lines = [
    "# PesaCast",
    "",
    "> PesaCast is a free, open source Android app that reads M-PESA payment messages (Kenya) and passes each payment on: to a desktop app, to a PesaCast server that people run themselves, or straight to their own software by signed webhook. It is not made by, or connected to, Safaricom.",
    "",
    "## Rules that matter",
    "",
    "- An M-PESA message is not proof of payment. It can be faked, late or missing. A person should approve each order. Safaricom's Daraja API can't confirm payments to a phone number, and those to a till only if Daraja is set up for that till. To release or credit automatically, take payments with Daraja instead.",
    "- Payments to a phone number and to a Buy Goods till are read. Payments to a paybill are not. A customer's payment that was reversed still says received. \"account\" is \"till\" or \"mpesa\"; never add the two up.",
    '- Check the signature on the raw request body before reading it as JSON. Only "direction": "received" is money coming in.',
    "- A payment can be sent more than once. Save it with a unique key on ref, time and direction, and match it to its order in the same database transaction.",
    "- Never ask for, print or store a signing secret, access token, API key or password outside the environment of the program that needs it.",
  ];
  for (const group of await menu()) {
    lines.push("", `## ${group.name}`, "");
    for (const { id, data } of group.pages) lines.push(link(data.title, new URL(`/docs/${id}.md`, site).href, data.description));
  }
  lines.push("", "## Exact formats", "", ...SPECS.map(([title, url, about]) => link(title, url, about)));
  return new Response(lines.join("\n") + "\n");
};
