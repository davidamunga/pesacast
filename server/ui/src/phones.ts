import type { TillNumber } from "./api"
import { ago, lastContact, since } from "./format"

export type PhoneState = NonNullable<TillNumber["phone_state"]>

export const batteryLow = (p: PhoneState) => p.battery !== undefined && p.battery < 15 && !p.charging

/** What keeps a phone's payments from arriving, or soon will. The first one counts. */
export const phoneTrouble = (p: PhoneState | undefined) =>
  !p ? undefined : p.offline ? "offline" : !p.reads_messages ? "messages" : batteryLow(p) ? "battery" : undefined

/** How a number's phone is, in one line. It is empty if no phone was connected yet. */
export function phoneLine({ heard_at, phone_state: p }: TillNumber) {
  switch (phoneTrouble(p)) {
    case "offline":
      return `Offline since ${since(p!.heard_at)}`
    case "messages":
      return "Can’t read M-PESA messages"
    case "battery":
      return `Battery at ${p!.battery}%, not charging`
  }
  if (p) return `Working, last contact ${ago(p.heard_at)}`
  return heard_at && `Last contact ${lastContact(heard_at)}. Update PesaCast on it to see if it’s working.`
}

/** The numbers whose payments may be missing now. */
export const silent = (numbers: TillNumber[]) => numbers.filter((n) => ["offline", "messages"].includes(phoneTrouble(n.phone_state) ?? ""))
