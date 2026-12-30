/** Light or dark, as chosen in this browser. It is not on the server: a phone at night and the screen in the shop can differ. */
export type Theme = "auto" | "light" | "dark"

const remembered = "pesacast-theme"

export function theme(): Theme {
  const saved = localStorage.getItem(remembered)
  return saved === "light" || saved === "dark" ? saved : "auto"
}

export function showTheme() {
  document.documentElement.dataset.theme = theme()
}

export function chooseTheme(next: Theme) {
  if (next === "auto") localStorage.removeItem(remembered)
  else localStorage.setItem(remembered, next)
  showTheme()
}

// Another tab of the same browser follows.
addEventListener("storage", (e) => (e.key === remembered || e.key === null) && showTheme())
