import { choose } from "./tabs"

const said = document.querySelector("[data-said]")!
const keys = /Mac|iPhone|iPad/.test(navigator.platform) ? "Press ⌘C" : "Press Ctrl+C"

/** Copies `text`. A browser can refuse: then `pre` is selected, so that the keys work. */
async function copy(button: HTMLElement, text: string, pre?: Element | null) {
  const label = button.querySelector("span")!
  const before = (label.dataset.before ??= label.textContent!)
  let now = "Copied"
  let full = now
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    now = pre ? keys : "Can’t copy here"
    full = pre ? `Copying is blocked. The text is selected: ${keys}` : "Copying is blocked in this browser"
    if (pre) getSelection()?.selectAllChildren(pre)
  }
  label.textContent = now
  said.textContent = full
  clearTimeout(Number(button.dataset.timer))
  button.dataset.timer = String(
    window.setTimeout(() => {
      label.textContent = before
      said.textContent = ""
    }, 4000),
  )
}

document.querySelectorAll<HTMLElement>("[data-copy]").forEach((button) => {
  const pre = button.closest("[data-code]")!.querySelector("pre")!
  button.addEventListener("click", () => copy(button, pre.textContent!, pre))
})

const page = document.querySelector<HTMLTemplateElement>("[data-page]")!.content.textContent!
document.querySelectorAll<HTMLElement>("[data-copy-page]").forEach((button) => {
  button.addEventListener("click", () => copy(button, page))
})

document.querySelectorAll<HTMLElement>("[data-tabs]").forEach((tabs) => {
  const panels = [...tabs.querySelectorAll<HTMLElement>(".tab")]
  choose(tabs.querySelector(".tab-list")!, (chosen) => panels.forEach((p, i) => p.toggleAttribute("data-on", i === chosen)))
})

const find = document.querySelector<HTMLInputElement>("#find")!
const small = document.querySelector<HTMLDetailsElement>(".menu-small")!
find.addEventListener("input", () => {
  const words = find.value.trim().toLowerCase()
  if (words) small.open = true
  document.querySelectorAll<HTMLElement>(".menu").forEach((menu) => {
    let any = false
    menu.querySelectorAll<HTMLElement>("[data-group]").forEach((group) => {
      let shown = false
      group.querySelectorAll("a").forEach((a) => {
        const match = a.textContent!.toLowerCase().includes(words)
        a.style.display = match ? "" : "none"
        shown ||= match
      })
      group.hidden = !shown
      any ||= shown
    })
    menu.querySelector<HTMLElement>("[data-none]")!.hidden = any
  })
})
