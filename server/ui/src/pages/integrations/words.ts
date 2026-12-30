import type { Webhook } from "../../api"
import { accountName, count, lastContact } from "../../format"

export const guide = "https://github.com/davidamunga/pesacast/blob/main/docs/server/integrate.md"

type Why = Pick<Webhook, "problem" | "status">

/** What went wrong with one try, for someone who may not have built the system. */
export function whatWentWrong({ problem, status = 0 }: Why): string {
  switch (problem) {
    case "timeout":
      return "It took longer than 10 seconds to answer."
    case "name":
      return "There is no website with this name. Check the address for typing mistakes."
    case "certificate":
      return "Its HTTPS certificate is not valid."
    case "not_allowed":
      return "The address is on a private network, which this server does not allow."
    case "unreachable":
      return "It could not be reached. It may be switched off."
  }
  if (status >= 300 && status < 400) return `It answered with a redirect (${status}). Enter the address that it leads to.`
  if (status === 401 || status === 403) return `It refused the signature (${status}). Check that it has the right signing secret.`
  if (status === 404) return "It has no page at this address (404)."
  if (status === 405) return "The page at this address does not accept payments (405)."
  if (status === 429) return "It is getting too many requests (429)."
  if (status >= 500) return `It had a problem of its own (${status}).`
  return `It did not accept the payment (${status}).`
}

/** How a webhook is doing: a few words for the list, and what to do about it for its page. */
export function state(w: Webhook): { short: string; title: string; text: string; bad: boolean } {
  const waiting = w.waiting > 0 ? ` ${count(w.waiting, "payment")} ${w.waiting === 1 ? "is" : "are"} waiting.` : ""
  switch (w.paused) {
    case "new":
      return { short: "Not started", title: "Not started yet", text: `Payments are kept for it until you start it.${waiting}`, bad: false }
    case "person":
      return { short: "Paused", title: "Paused", text: `Payments are kept for it until you start it again.${waiting}`, bad: false }
    case "refused":
      return { short: "Stopped", title: "Stopped: it refused a payment", text: `${whatWentWrong(w)}${waiting}`, bad: true }
    case "gave_up":
      return { short: "Stopped", title: "Stopped: it was down for a day", text: `${whatWentWrong(w)}${waiting}`, bad: true }
    case "restored":
      return { short: "Paused", title: "Paused after a restore", text: `Start it only if no other server is sending the same payments.${waiting}`, bad: true }
  }
  if (w.problem) {
    const next = w.next_at && new Date(w.next_at).getTime() > Date.now() ? ` Trying again ${lastContact(w.next_at)}.` : ""
    return { short: "Not getting through", title: "Not getting through", text: `${whatWentWrong(w)}${next}${waiting}`, bad: true }
  }
  if (w.waiting > 0) return { short: "Sending", title: "Sending", text: waiting.trim(), bad: false }
  return { short: "Working", title: "Working", text: w.delivered_at ? `Last payment sent ${lastContact(w.delivered_at)}.` : "The next payment will be sent as it arrives.", bad: false }
}

export const gets = ({ money_out }: Pick<Webhook, "money_out">) => (money_out ? "All money movements" : "Money received")

/** Which payments a webhook or key gets. */
export function sees(a: Pick<Webhook, "every_number" | "numbers" | "account" | "money_out" | "balances">) {
  const from = a.every_number ? "all numbers" : count(a.numbers.length, "number")
  return `${gets(a)} for ${from}${a.account ? `, ${accountName(a.account)} only` : ""}${a.balances ? ", with balances" : ""}`
}
