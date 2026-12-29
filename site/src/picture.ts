import { readFile } from "node:fs/promises";
import satori from "satori";
import sharp from "sharp";

// From the project folder, because the build runs this file from a copy elsewhere.
const font = (weight: number) => readFile(`node_modules/@fontsource/inter/files/inter-latin-${weight}-normal.woff2`);
const logo = readFile("src/assets/logo.png", "base64");

type Style = Record<string, string | number>;
const box = (style: Style, ...children: unknown[]) => ({ type: "div", props: { style: { display: "flex", ...style }, children } });
const text = (style: Style, words: string) => ({ type: "div", props: { style: { display: "block", ...style }, children: words } });

/** The picture that shows when someone shares a link to this page. The homepage has its own, in design/og.html. */
export async function picture(where: string, title: string, about: string) {
  const image = { type: "img", props: { src: `data:image/png;base64,${await logo}`, width: 60, height: 60 } };
  const page = box(
    { boxSizing: "border-box", width: "100%", height: "100%", flexDirection: "column", justifyContent: "space-between", padding: "64px 72px", background: "#f0f0f2", color: "#161618", fontFamily: "Inter" },
    box({ alignItems: "center", fontSize: 32, fontWeight: 600 }, image, text({ marginLeft: 16 }, "PesaCast"), text({ marginLeft: 14, fontWeight: 400, color: "#5c5c64" }, where)),
    box(
      { flexDirection: "column" },
      text({ fontSize: title.length > 26 ? 88 : 100, fontWeight: 700, lineHeight: 1.05, letterSpacing: "-0.04em", textWrap: "balance" }, title),
      text({ marginTop: 28, maxWidth: 960, fontSize: 31, lineHeight: 1.45, color: "#5c5c64" }, about),
    ),
  );
  const svg = await satori(page as Parameters<typeof satori>[0], {
    width: 1200,
    height: 630,
    fonts: await Promise.all(([400, 600, 700] as const).map(async (weight) => ({ name: "Inter", weight, data: await font(weight) }))),
  });
  return sharp(Buffer.from(svg)).png({ palette: true }).toBuffer();
}
