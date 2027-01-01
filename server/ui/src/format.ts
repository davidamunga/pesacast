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
const clock24 = new Intl.DateTimeFormat("en-GB", { timeZone: zone, hour: "2-digit", minute: "2-digit" })
const day = 24 * 60 * 60 * 1000

/** As in the messages that alerts send. */
export const inMessage = { time: (at: string) => clock24.format(new Date(at)), money: (cents: number) => (cents / 100).toLocaleString("en-US", { minimumFractionDigits: 2 }) }

export const time = (at: string | number) => clock.format(new Date(at))
export const dateAndTime = (at: string) => `${fullDate.format(new Date(at))}, ${time(at)}`
export const weekdayName = (at: number) => weekday.format(at)

/** The day some days ago, as "Mon" or "14 Dec". */
export const daysAgo = (days: number, now: number, look: "weekday" | "date") => (look === "weekday" ? shortWeekday : dayAndMonth).format(now - days * day)

export const inSentence = (dayName: string) => dayName.replace(/^(Today|Yesterday|Tomorrow)\b/, (d) => d.toLowerCase())
export const lastContact = (at: string) => `${inSentence(dayName(at))}, ${time(at)}`


/** The same without "today", as in "since 2:10 PM". */
export const since = (at: string) => (dayName(at) === "Today" ? time(at) : lastContact(at))

/** As "4 minutes ago". Only for what is new: after an hour, or if the clocks differ, it is the time. */
export function ago(at: string, now = Date.now()) {
  const minutes = Math.floor((now - new Date(at).getTime()) / 60_000)
  if (minutes < -1 || minutes >= 60) return lastContact(at)
  return minutes < 1 ? "just now" : `${count(minutes, "minute")} ago`
}

export const fileSize = (bytes: number) => (bytes < 1e6 ? `${Math.max(1, Math.round(bytes / 1e3))} KB` : bytes < 1e9 ? `${(bytes / 1e6).toFixed(1)} MB` : `${(bytes / 1e9).toFixed(1)} GB`)

export const count = (n: number, one: string) => `${n === 0 ? "No" : n.toLocaleString("en-US")} ${one}${n === 1 ? "" : "s"}`

/** What a person is called in a heading or on a button. */
export const firstName = (name: string) => name.trim().split(/\s+/)[0] ?? name

/** When something ends, as "Tomorrow, 2:15 PM". */
export function until(at: string, now = Date.now()) {
  const tomorrow = date.format(new Date(at)) === date.format(now + day)
  return `${tomorrow ? "Tomorrow" : dayName(at, now)}, ${time(at)}`
}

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
/** The balance went up, also by the owner's own money. */
const wentUp = (p: Payment) => cameIn(p) || ["deposited", "reversed", "settlement_in"].includes(p.direction)
export const signed = (p: Payment) => (wentUp(p) ? "+" : "−") + money(p.amount)

const accounts: Record<string, string> = { till: "Till", mpesa: "M-PESA" }
export const accountName = (account: string) => accounts[account] ?? account

/** The owner's own money that went from one place to another, or came back. It is neither income nor spending. */
const moved: Record<string, string> = { deposited: "Cash deposited", reversed: "Payment reversed", settlement_in: "Settlement in", settlement_out: "Settled to head office" }
export const movedAs = (p: Payment) => moved[p.direction] ?? (p.direction === "withdrawn" && p.account === "till" ? "Withdrawn from till" : undefined)

/** Its account and what happened, for a line of small text. An ordinary M-PESA payment needs neither. `both` is for lists that mix the accounts. */
export const kind = (p: Payment, both = false) => {
  const how = movedAs(p)
  const account = p.direction !== "withdrawn" && (p.account === "till" || (how && both)) ? accountName(p.account) : undefined
  return [how, account].filter(Boolean).map((word) => ` · ${word}`).join("")
}

/** Why money that only moved is in no total. */
export function notCounted(p: Payment) {
  if (p.direction.startsWith("settlement_")) return "Not counted as received. Customers had already paid this money."
  if (p.direction === "deposited") return "Not counted as received. It is cash that was put into this account."
  if (p.direction === "reversed") return "Not counted as received. It is your own payment that came back."
  if (p.direction === "withdrawn" && p.account === "till") return "This money left the till. If it went to your M-PESA, it also shows there as received."
}

/** Names come from a message, and can be missing. */
export const who = (p: Payment) => p.party || (cameIn(p) ? "Unknown sender" : movedAs(p) ? "Unknown" : "Unknown receiver")
