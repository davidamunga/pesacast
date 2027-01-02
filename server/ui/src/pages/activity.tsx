import { infiniteQueryOptions, useInfiniteQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import { ask, type Entry } from "../api"
import { Heading, Line, Panel, Up } from "../components/frame"
import { Gear, KeyIcon, Lock, Phone, Plug, Save, Shop, Warning } from "../components/icons"
import { Button } from "../components/ui/button"
import { count, dayName, lastContact, time } from "../format"
import { Trouble } from "./states"

const activity = infiniteQueryOptions({
  queryKey: ["activity"],
  queryFn: ({ pageParam }) => ask("get", "/api/activity", undefined, { query: { before: pageParam } }),
  initialPageParam: undefined as string | undefined,
  getNextPageParam: (last) => (last.more ? last.entries.at(-1)?.id : undefined),
})

/** What was done, in words. A new action has none until it is added here, and then this does not compile. */
const words: Record<Entry["action"], (e: Entry) => string> = {
  "server.set_up": () => "Set up PesaCast",
  "server.restored": () => "Restored a backup",
  "server.address_changed": (e) => `Changed the address to ${e.detail}`,
  "server.updates_on": () => "Turned on the check for updates",
  "server.updates_off": () => "Turned off the check for updates",
  "server.second_step_needed": () => "Made owners and managers use more than a password",
  "server.second_step_optional": () => "Let owners and managers use only a password",
  "server.sign_ins_changed": (e) => {
    const [days, hours] = (e.detail ?? "").match(/\d+/g) ?? []
    return `Made sign-ins last ${count(Number(days), "day")}, or ${count(Number(hours), "hour")} on shared devices`
  },
  "server.email_set_up": () => "Set up email",
  "server.email_changed": () => "Changed how email is sent",
  "server.email_tested": () => "Sent a test email",
  "server.email_off": () => "Turned off email",
  "server.sms_set_up": () => "Set up SMS",
  "server.sms_changed": () => "Changed how SMS are sent",
  "server.sms_tested": () => "Sent a test SMS",
  "server.sms_limit_changed": (e) => `Changed the limit to ${e.detail} SMS a day`,
  "server.sms_off": () => "Turned off SMS",
  "backup.downloaded": () => "Downloaded a backup",
  "person.signed_in": () => "Signed in",
  "person.sign_in_failed": (e) => (e.item ? `Wrong password for ${e.item}` : "Tried to sign in with an unknown email"),
  "person.password_wrong": () => "Entered a wrong current password",
  "person.session_ended": (e) => (e.detail ? `Signed out ${e.detail}` : "Signed out all other devices"),
  "person.renamed": (e) => `Changed their name to ${e.detail}`,
  "person.email_changed": () => "Changed their email",
  "person.password_changed": () => "Changed their password",
  "person.reset_link_made": (e) => `Made a link to reset the password of ${e.item}`,
  "person.password_reset": () => "Set a new password with a reset link",
  "person.two_step_on": () => "Turned on two-step sign-in",
  "person.two_step_off": () => "Turned off two-step sign-in",
  "person.two_step_moved": () => "Moved two-step sign-in to another app",
  "person.recovery_codes_made": () => "Made new recovery codes",
  "person.recovery_code_used": () => "Used a recovery code",
  "person.code_wrong": (e) => `Wrong code for ${e.item}`,
  "person.passkey_added": (e) => `Added a passkey in ${e.detail}`,
  "person.passkey_removed": (e) => `Removed the passkey from ${e.detail}`,
  "person.second_step_reset": (e) => `Reset how ${e.item} signs in`,
  "person.invited": (e) => `Invited ${e.item}`,
  "person.invite_removed": (e) => `Ended the invite for ${e.item}`,
  "person.joined": (e) => (e.item && e.item !== e.by?.name ? `Joined with the invite for ${e.item}` : "Joined with an invite"),
  "person.access_changed": (e) => `Changed what ${e.item} can do`,
  "person.signed_out": (e) => `Signed out ${e.item} everywhere`,
  "person.removed": (e) => `Removed ${e.item}`,
  "business.added": (e) => `Added the business ${e.item}`,
  "business.renamed": (e) => `Renamed ${e.item} to ${e.detail}`,
  "business.look_changed": (e) => `Changed the logo or color of ${e.item}`,
  "business.sms_sender_changed": (e) => (e.detail ? `Changed the SMS sender of ${e.item} to ${e.detail}` : `Changed the SMS sender of ${e.item} to the server’s`),
  "business.payments_exported": () => "Exported payments",
  "number.added": (e) => `Added the number ${e.item}`,
  "number.changed": (e) => `Changed the number ${e.item}`,
  "number.removed": (e) => `Removed the number ${e.item}`,
  "number.phone_replaced": (e) => `Started connecting a new phone for ${e.item}`,
  "key.added": (e) => `Made the API key ${e.item}`,
  "key.removed": (e) => `Removed the API key ${e.item}`,
  "webhook.added": (e) => `Added the webhook ${e.item}`,
  "webhook.changed": (e) => `Changed the webhook ${e.item}`,
  "webhook.redirected": (e) => `Changed the address of the webhook ${e.item}`,
  "webhook.removed": (e) => `Removed the webhook ${e.item}`,
  "webhook.secret_replaced": (e) => `Made a new secret for the webhook ${e.item}`,
  "webhook.started": (e) => `Started the webhook ${e.item}`,
  "webhook.paused": (e) => `Paused the webhook ${e.item}`,
  "webhook.sent_again": (e) => `Sent payments again to the webhook ${e.item}`,
  "alert.added": (e) => `Added the alert ${e.item}`,
  "alert.changed": (e) => `Changed the alert ${e.item}`,
  "alert.removed": (e) => `Removed the alert ${e.item}`,
  "alert.turned_on": (e) => `Turned on the alert ${e.item}`,
  "alert.turned_off": (e) => `Turned off the alert ${e.item}`,
  "recipient.added": () => "Added someone who can get alerts",
  "recipient.tested": () => "Sent a test alert",
  "recipient.removed": () => "Removed someone who got alerts",
}

const changes: Record<NonNullable<Entry["changes"]>[number], (e: Entry) => string> = {
  name: (e) => `new name ${e.detail}`,
  phone: () => "new phone or till number",
  money_out_on: () => "sees money out",
  money_out_off: () => "no longer sees money out",
  balances_on: () => "sees balances",
  balances_off: () => "no longer sees balances",
  every_number: () => "every number",
  some_numbers: () => "only chosen numbers",
  other_numbers: () => "different numbers",
  till_only: () => "only the till",
  mpesa_only: () => "only M-PESA",
  both_accounts: () => "till and M-PESA",
  role_owner: () => "owner",
  role_manager: () => "manager",
  role_finance: () => "finance",
  role_viewer: () => "viewer",
  businesses: (e) => `sees ${e.detail}`,
  by_email: () => "by email",
  by_sms: () => "by SMS",
}

function what(e: Entry) {
  const all = (e.changes ?? []).map((c) => changes[c](e)).join(", ")
  return all && all.charAt(0).toUpperCase() + all.slice(1)
}

const wrong = (e: Entry) => e.action === "person.sign_in_failed" || e.action === "person.password_wrong" || e.action === "person.code_wrong"

const icons: Record<string, ReactNode> = { server: <Gear />, backup: <Save />, person: <Lock />, business: <Shop />, number: <Phone />, key: <KeyIcon />, webhook: <Plug /> }

function about(e: Entry) {
  const who = e.by?.name ?? (wrong(e) ? "Not signed in" : "A command on the server")
  const browser = e.action === "person.signed_in" || e.action === "person.password_reset" || e.action === "server.set_up" ? e.detail : undefined
  // The other changes to a business already say which one.
  const business = e.action.startsWith("business.") && e.action !== "business.payments_exported" ? undefined : e.business?.name
  // They can go on after midnight.
  const last = e.last_at && (dayName(e.last_at) === dayName(e.at) ? time(e.last_at) : lastContact(e.last_at))
  const when = last && last !== time(e.at) ? `${time(e.at)} to ${last}` : time(e.at)
  return [who, business, browser, e.times > 1 && count(e.times, "time"), when].filter(Boolean).join(" · ")
}

function Details({ of }: { of: Entry }) {
  const more = what(of)
  return (
    <>
      {more && <span className="block text-ink">{more}</span>}
      {about(of)}
    </>
  )
}

export function Activity() {
  const found = useInfiniteQuery(activity)
  const days = byDay(found.data?.pages.flatMap((p) => p.entries) ?? [])
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <div className="grid gap-5">
        <Up>
          <Link to="/settings">Settings</Link>
        </Up>
        <Heading title="Activity" text="Sign-ins, changes and downloads on this server. Entries can’t be edited or deleted here." />
      </div>
      {found.data ? (
        <>
          {days.map((day) => (
            <section key={day.name} aria-label={day.name} className="grid grid-cols-[minmax(0,1fr)] gap-2.5">
              <h2 className="px-1 font-semibold">{day.name}</h2>
              <Panel>
                <ul className="divide-y divide-line">
                  {day.entries.map((e) => (
                    <li key={e.id}>
                      <Line icon={wrong(e) ? <Warning /> : icons[e.action.split(".")[0] ?? ""]} warn={wrong(e)} title={words[e.action](e)} text={<Details of={e} />} />
                    </li>
                  ))}
                </ul>
              </Panel>
            </section>
          ))}
          {days.length === 0 && <p className="px-1 text-muted">Nothing yet. It starts with the next sign-in or change.</p>}
          {found.hasNextPage && (
            <div className="flex *:w-auto">
              <Button look="raised" onClick={() => !found.isFetchingNextPage && void found.fetchNextPage()}>
                {found.isFetchingNextPage ? "Loading…" : found.isFetchNextPageError ? "Try again" : "Show more"}
              </Button>
            </div>
          )}
        </>
      ) : found.error ? (
        <Trouble error={found.error} again={() => void found.refetch()} />
      ) : (
        <div role="status" aria-label="Loading activity" className="wait bone h-[136px] rounded-2xl" />
      )}
    </main>
  )
}

function byDay(entries: Entry[]) {
  const days: { name: string; entries: Entry[] }[] = []
  for (const e of entries) {
    const name = dayName(e.at)
    const last = days.at(-1)
    if (last?.name === name) last.entries.push(e)
    else days.push({ name, entries: [e] })
  }
  return days
}
