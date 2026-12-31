import { encode } from "uqr"
import { read } from "./setup-link"

const find = <E extends Element = HTMLElement>(name: string) => document.querySelector<E>(`[data-${name}]`)!
const titles = { phone: "Connect PesaCast", computer: "Open this on the phone", broken: "This link isn’t complete" }

/** Everything from the link is written as text, never as HTML: a stranger may have made it. */
function show(part: keyof typeof titles) {
  find("title").textContent = titles[part]
  document.querySelectorAll<HTMLElement>("[data-for]").forEach((e) => (e.hidden = e.dataset.for !== part))
  find("warning").hidden = part === "broken"
}

function draw(text: string) {
  const { size, data } = encode(text, { ecc: "M", border: 2 })
  const code = find<SVGElement>("code")
  code.setAttribute("viewBox", `0 0 ${size} ${size}`)
  const path = data.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join("")
  code.querySelector("path")!.setAttribute("d", path)
}

function start() {
  const link = read(location.hash)
  if (!link) return show("broken")
  document.querySelectorAll("[data-host]").forEach((e) => (e.textContent = link.host))
  find<HTMLAnchorElement>("open").href = link.open(new URL("/docs/phone", location.href).href)
  draw(link.link)
  show(/Android/i.test(navigator.userAgent) ? "phone" : "computer")
}

find("here").addEventListener("click", () => {
  show("phone")
  find("title").focus()
})
addEventListener("hashchange", start) // someone pasted another link into the same tab
start()
