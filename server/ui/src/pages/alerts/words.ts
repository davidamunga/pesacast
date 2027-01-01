import type { Alert, AlertResult, Alerts, Payment, Recipient, TillNumber } from "../../api"
import { dayName, inMessage, lastContact, money } from "../../format"

export type Kind = Recipient["kind"]
export type Way = Alert["direction"]
type Problem = AlertResult["messages"][number]["problem"]

export const kindName = { sms: "SMS", email: "email" } as const
const many = (n: number) => n.toLocaleString("en-US")
const two = (n: number) => `${String(n).padStart(2, "0")}:00`
export const hour = two

export const together = (all: string[]) => (all.length > 1 ? `${all.slice(0, -1).join(", ")} and ${all.at(-1)}` : (all[0] ?? ""))

/** What an alert looks for, with amounts as they are written. */
export type Only = { direction: Way; account?: string; number?: string; lowest?: string; highest?: string; word?: string; hours?: { from: number; to: number } }

export const only = (a: Alert): Only => ({ ...a, lowest: a.lowest ? money(a.lowest) : undefined, highest: a.highest ? money(a.highest) : undefined })

/** One number, or any with an account. */
export function where({ account, number }: Pick<Only, "account" | "number">, numbers: TillNumber[] = []) {
  if (!number) return account === "till" ? "a till" : account === "mpesa" ? "an M-PESA number" : ""
  const name = numbers.find((n) => n.id === number)?.name ?? "a number that was removed"
  return account ? `${name} (${account === "till" ? "till" : "M-PESA"})` : name
}

const sums = ({ lowest, highest }: Only) => (lowest && highest ? `KES ${lowest} to ${highest}` : lowest ? `KES ${lowest} or more` : highest ? `KES ${highest} or less` : "")

/** As in "KES 10,000 or more comes in on a till". */
export function happens(o: Only, numbers?: TillNumber[]) {
  const into = o.direction === "in", at = where(o, numbers)
  return [
    `${sums(o) || "money"} ${into ? "comes in" : "goes out"}`,
    at && `${into ? "on" : "from"} ${at}`,
    o.hours && `between ${two(o.hours.from)} and ${two(o.hours.to)}`,
    o.word && `with “${o.word}” in the name`,
  ].filter(Boolean).join(" ")
}

/** The same without which way, for a line of facts. Empty if it is for every payment. */
export function conditions(o: Only, numbers?: TillNumber[]) {
  const at = where(o, numbers).replace(/^an? /, o.number ? "$&" : "any ")
  const all = [at, sums(o), o.hours && `${two(o.hours.from)} to ${two(o.hours.to)}`, o.word && `“${o.word}” in the name`].filter(Boolean).join(", ")
  return all.charAt(0).toUpperCase() + all.slice(1)
}

export const people = (a: Alert, all: Recipient[]) => a.actions.map((x) => all.find((r) => r.id === x.recipient)).filter((r) => !!r)
export const tells = (to: Pick<Recipient, "kind" | "name">[]) => to.map((r) => `${kindName[r.kind]} ${r.name}`)

export function sentence(o: Only, to: Pick<Recipient, "kind" | "name">[], numbers?: TillNumber[]) {
  return `When ${happens(o, numbers)}, ${to.length ? together(tells(to)) : "nobody gets a message"}.`
}

/** How it is doing, in a few words for the list. */
export function note(a: Alert, to: Recipient[]): { text: string; bad?: boolean } {
  if (a.paused && a.actions.length === 0) return { text: "Off. Nobody is left to send to", bad: true }
  if (a.paused === "restored") return { text: "Off since a backup was put back", bad: true }
  if (a.paused) return { text: "Off" }
  const { last } = a
  if (last?.problem === "alert_limit" && dayName(last.at) === "Today") return { text: `Stopped until midnight. Its limit of ${many(a.sms_limit)} SMS a day is used up.`, bad: true }
  if (last?.state === "failed") return { text: last.problem === "late" ? "Nothing sent for the last payment, which came in late" : `The last ${kindName[last.kind]} was not sent`, bad: true }
  if (last?.state === "unsure") return { text: `The last ${kindName[last.kind]} may not have been sent`, bad: true }
  if (to.some((r) => !r.tested_at)) return { text: "Not tested yet" }
  return { text: last ? `Last sent ${lastContact(last.at)}` : "Nothing sent yet" }
}

const provider: Problem[] = ["settings", "message", "insecure", "sign_in", "refused", "timeout", "name", "certificate", "not_allowed", "unreachable", "failed"]
/** Something that an owner can look at in Settings. */
export const inSettings = (problem: Problem) => provider.includes(problem) || problem === "not_set_up" || problem === "paused"

export function why(kind: Kind, problem: Problem): string {
  const of = kindName[kind]
  switch (problem) {
    case "sign_in":
      return `Your ${of} provider refused the ${kind === "sms" ? "key or password" : "username or password"}.`
    case "refused":
      return kind === "sms" ? "Your SMS provider refused it. You may have no credit left there." : "Your email provider refused it."
    case "message":
      return kind === "sms" ? "Your SMS provider can’t send to this number." : "An email can’t be sent to this address."
    case "timeout":
    case "name":
    case "unreachable":
      return `Your ${of} provider could not be reached.`
    case "certificate":
    case "insecure":
      return `The connection to your ${of} provider was not safe.`
    case "not_allowed":
      return `Your ${of} provider is on a private network, which this server does not allow.`
    case "no_receipt":
      return `Your provider did not answer. It is not sent again, so that ${kind === "sms" ? "you do not pay twice" : "nobody gets it twice"}.`
    case "late":
      return "The payment reached your server more than an hour late."
    case "alert_limit":
      return "This alert had sent as many SMS as it may in a day."
    case "limit":
      return kind === "sms" ? "Your server had sent as many SMS as it may in a day." : "Your server had sent as many emails as it may in a day."
    case "not_set_up":
      return `${kind === "sms" ? "SMS" : "Email"} is not set up.`
    case "paused":
      return `${kind === "sms" ? "SMS" : "Email"} waits for a test, since a backup was put back.`
    case "changed":
      return "The alert was changed or turned off before it went out."
  }
  return "Something went wrong on your server."
}

/** What keeps messages from going out now, if anything does. */
export function trouble(all: Alerts, kind: Kind): { title: string; text: string } | undefined {
  const channel = all[kind]
  const name = kind === "sms" ? "SMS" : "Email"
  if (!channel.daily_limit) return { title: `${name} is not set up.`, text: `Alerts can’t send ${kind === "sms" ? "SMS" : "email"} until it is.` }
  if (!channel.ready) return { title: `${name} is paused since a backup was put back.`, text: "Send a test to start it again." }
  const [last] = all.alerts.flatMap((a) => (a.last?.kind === kind ? [a.last] : [])).sort((a, b) => b.at.localeCompare(a.at))
  if (last?.state !== "failed" || !provider.includes(last.problem)) return
  return { title: "The last message did not go out.", text: why(kind, last.problem) }
}

export const texts: Record<Kind, Record<Way, string>> = {
  sms: {
    in: "[business] got KES [amount] from [name] at [time]. Code [code].",
    out: "[business] paid KES [amount] to [name] at [time]. Code [code].",
  },
  email: {
    in: "KES [amount] came in from [name] at [time].\nReceived on: [your number]\nCode: [code]",
    out: "KES [amount] went out to [name] at [time].\nPaid from: [your number]\nCode: [code]",
  },
}

export const blanks = ["amount", "name", "code", "time", "your number", "business"] as const

/** What the server puts in a blank. Without a payment, it is what a test says. */
function filled(blank: string, business: string, p?: Payment): string | undefined {
  switch (blank.trim().toLowerCase()) {
    case "amount":
      return p ? inMessage.money(p.amount) : "1,000.00"
    case "name":
      return p ? p.party || "no name" : "Test Person"
    case "code":
      return p?.ref ?? "TEST000000"
    case "time":
      return p ? inMessage.time(p.time) : "14:32"
    case "your number":
      return p?.number.name ?? "Your number"
    case "business":
      return business
  }
}

const blank = /(\[[^[\]]*\])/

/** A text in pieces, of which some came from the payment. */
export const preview = (text: string, business: string, p?: Payment) =>
  text.split(blank).filter(Boolean).map((part) => {
    const from = blank.test(part) ? filled(part.slice(1, -1), business, p) : undefined
    return { text: from ?? part, from: from !== undefined }
  })

export const unknown = (text: string) => text.split(blank).find((part) => blank.test(part) && filled(part.slice(1, -1), "") === undefined)

/** "10,000" and "10000.50" in cents, but never a guess: "10k" is a mistake, and not 10. */
export function cents(typed: string) {
  const t = typed.trim()
  return /^(\d{1,3}(,\d{3})+|\d+)(\.\d{1,2})?$/.test(t) && t.length < 16 ? Math.round(Number(t.replace(/,/g, "")) * 100) : undefined
}
