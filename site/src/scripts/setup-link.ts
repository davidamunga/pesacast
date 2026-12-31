/**
 * Reads a setup link: https://pesacast.com/connect#to=<https address>&code=<one-time code> (ADR-0044).
 * The Android app follows the same rules, in ConnectLink.kt. Both are tested with docs/setup-link-cases.json.
 */
export const PAGE = "https://pesacast.com/connect"

const address = /^https:\/\/([a-z0-9.-]+)(?::(\d{1,5}))?(?:[/?][^\s#"<>\\^`{|}[\]]*)?$/i

export interface SetupLink {
  /** Who the phone will be connected to. */
  host: string
  to: string
  /** The same link, with nothing in it that we did not check. */
  link: string
  /** Opens the app itself, or `otherwise` if it is not there. For a link in a page on Android. */
  open: (otherwise: string) => string
}

export function read(hash: string): SetupLink | undefined {
  const fields = new URLSearchParams(hash.slice(1))
  const [to, ...others] = fields.getAll("to")
  const [code, ...codes] = fields.getAll("code")
  if (!to || !code || others.length || codes.length) return
  if (!/^[A-Za-z0-9_-]{20,200}$/.test(code) || to.length > 500 || /[^\x21-\x7e]/.test(to)) return
  const [, name, port = "443"] = address.exec(to) ?? []
  // The browser's own reading must agree, or this page would show another host than the phone.
  if (!name || !URL.canParse(to) || new URL(to).hostname !== name.toLowerCase() || Number(port) < 1) return
  const after = `#to=${to.replace(/[%&+]/g, encodeURIComponent)}&code=${code}`
  return {
    host: name.toLowerCase() + (Number(port) === 443 ? "" : `:${Number(port)}`),
    to,
    link: PAGE + after,
    open: (otherwise) =>
      `intent${PAGE.slice("https".length)}#to=${encodeURIComponent(to)}&code=${code}` +
      `#Intent;scheme=https;package=com.pesacast.android;S.browser_fallback_url=${encodeURIComponent(otherwise)};end`,
  }
}
