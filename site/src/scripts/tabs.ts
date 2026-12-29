/** Lets the buttons in `list` choose which of `panels` shows. */
export function choose(list: Element, show: (chosen: number) => void) {
  const buttons = [...list.querySelectorAll("button")]
  buttons.forEach((button, i) =>
    button.addEventListener("click", () => {
      buttons.forEach((b) => b.setAttribute("aria-pressed", String(b === button)))
      show(i)
    }),
  )
}
