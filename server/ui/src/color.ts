import { useLayoutEffect, type CSSProperties } from "react"

type Rgb = [number, number, number]

/** What a business can choose from. It can also have any other color. */
export const colors = [
  ["", "PesaCast green"],
  ["#0f766e", "Teal"],
  ["#1d4ed8", "Blue"],
  ["#7e22ce", "Purple"],
  ["#be185d", "Pink"],
  ["#b91c1c", "Red"],
  ["#c2410c", "Orange"],
  ["#262626", "Black"],
] as const

const black: Rgb = [0, 0, 0]
const white: Rgb = [255, 255, 255]
// The surfaces with the least contrast that links are on: --fill in style.css, light and dark.
const lightFill: Rgb = [0xee, 0xee, 0xf2]
const darkFill: Rgb = [0x2f, 0x2f, 0x36]

const read = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as Rgb
const write = (c: Rgb) => "#" + c.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")
const mix = (c: Rgb, to: Rgb, much: number) => c.map((v, i) => v + (to[i]! - v) * much) as Rgb

function light(c: Rgb) {
  const [r, g, b] = c.map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4)) as Rgb
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(a: Rgb, b: Rgb) {
  const [x, y] = [light(a), light(b)]
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

/** The color itself, or the nearest darker or lighter one that can be read on a surface. */
function readable(c: Rgb, on: Rgb, to: Rgb) {
  let much = 0
  while (much < 1 && contrast(mix(c, to, much), on) < 4.6) much += 0.02
  return mix(c, to, Math.min(much, 1))
}

/** The colors of what you can press, made from the one that a business chose. */
export function accent(color: string): Record<string, string> {
  if (!/^#[0-9a-f]{6}$/.test(color)) return {}
  const c = read(color)
  const button = readable(c, white, black)
  return {
    "--accent": `light-dark(${write(readable(c, lightFill, black))}, ${write(readable(c, darkFill, white))})`,
    "--button-top": write(button),
    "--button-end": write(mix(button, black, 0.14)),
  }
}

export const accentStyle = (color: string) => accent(color) as CSSProperties

/** Gives the whole page the color of a business, while it is about that business. */
export function useAccent(color = "") {
  useLayoutEffect(() => {
    const page = document.documentElement.style
    const names = Object.entries(accent(color)).map(([name, value]) => (page.setProperty(name, value), name))
    return () => names.forEach((name) => page.removeProperty(name))
  }, [color])
}
