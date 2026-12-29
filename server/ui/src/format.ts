import type { Payment } from "./api"

// Days and times are Kenya's, wherever the page is opened.
const zone = "Africa/Nairobi"
const clock = new Intl.DateTimeFormat("en-US", { timeZone: zone, hour: "numeric", minute: "2-digit" })
const date = new Intl.DateTimeFormat("en-CA", { timeZone: zone })
const weekday = new Intl.DateTimeFormat("en-GB", { timeZone: zone, weekday: "long" })
const shortDate = new Intl.DateTimeFormat("en-GB", { timeZone: zone, weekday: "short", day: "numeric", month: "short" })
const fullDate = new Intl.DateTimeFormat("en-GB", { timeZone: zone, day: "numeric", month: "short", year: "numeric" })
const shortWeekday = new Intl.DateTimeFormat("en-GB", { timeZone: zone, weekday: "short" })
const dayAndMonth = new Intl.DateTimeFormat("en-GB", { timeZone: zone, day: "numeric", month: "short" })
const day = 24 * 60 * 60 * 1000

export const time = (at: string | number) => clock.format(new Date(at))
export const dateAndTime = (at: string) => `${fullDate.format(new Date(at))}, ${time(at)}`
export const weekdayName = (at: number) => weekday.format(at)

/** The day some days ago, as "Mon" or "14 Dec". */
export const daysAgo = (days: number, now: number, look: "weekday" | "date") => (look === "weekday" ? shortWeekday : dayAndMonth).format(now - days * day)

export const inSentence = (dayName: string) => dayName.replace(/^(Today|Yesterday)$/, (d) => d.toLowerCase())
export const lastContact = (at: string) => `${inSentence(dayName(at))}, ${time(at)}`

export const fileSize = (bytes: number) => (bytes < 1e6 ? `${Math.max(1, Math.round(bytes / 1e3))} KB` : bytes < 1e9 ? `${(bytes / 1e6).toFixed(1)} MB` : `${(bytes / 1e9).toFixed(1)} GB`)

export const count = (n: number, one: string) => `${n === 0 ? "No" : n.toLocaleString("en-US")} ${one}${n === 1 ? "" : "s"}`

/** Today, Yesterday, or the date. */
export function dayName(at: string, now = Date.now()) {
  const that = date.format(new Date(at))
  if (that === date.format(now)) return "Today"
  if (that === date.format(now - day)) return "Yesterday"
  return (that.slice(0, 4) === date.format(now).slice(0, 4) ? shortDate : fullDate).format(new Date(at))
}

/** Whole shillings stay whole: 1,200 and 1,200.50. */
export const money = (cents: number) =>
  (cents / 100).toLocaleString("en-US", cents % 100 === 0 ? {} : { minimumFractionDigits: 2, maximumFractionDigits: 2 }).replace("-", "−")

export const cameIn = (p: Payment) => p.direction === "received"
export const signed = (p: Payment) => (cameIn(p) ? "+" : "−") + money(p.amount)

/** Names come from a message, and can be missing. */
export const who = (p: Payment) => p.party || (cameIn(p) ? "Unknown sender" : "Unknown receiver")
