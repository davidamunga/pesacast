import type { components, paths } from "./api.gen"

export type Refused = components["schemas"]["Refusal"]
export type Session = { state: "setup" | "signed_out"; person?: undefined; two_step?: undefined; passkey?: undefined; must_set_up?: undefined; passkeys_at?: string; shared_hours?: number } | components["schemas"]["SignedIn"]
export type Business = components["schemas"]["Business"]
export type Person = components["schemas"]["Person"]
export type Payment = components["schemas"]["Payment"]
export type PaymentList = components["schemas"]["PaymentList"]
export type Totals = components["schemas"]["Totals"]
export type TillNumber = components["schemas"]["Number"]
export type Settings = components["schemas"]["Settings"]
export type Messages = components["schemas"]["Messages"]
export type EmailSettings = components["schemas"]["EmailSettings"]
export type SMSSettings = components["schemas"]["SMSSettings"]
export type Tried = components["schemas"]["Tried"]
export type Backup = components["schemas"]["Backup"]
export type Entry = components["schemas"]["Entry"]
export type Integrations = components["schemas"]["Integrations"]
export type Webhook = components["schemas"]["Webhook"]
export type Key = components["schemas"]["Key"]
export type Delivery = components["schemas"]["Delivery"]
export type Alert = components["schemas"]["Alert"]
export type AlertForm = components["schemas"]["AlertForm"]
export type AlertToTry = components["schemas"]["AlertToTry"]
export type AlertTried = components["schemas"]["AlertTried"]
export type AlertResult = components["schemas"]["AlertResult"]
export type Alerts = components["schemas"]["Alerts"]
export type Recipient = components["schemas"]["Recipient"]
export type Connection = components["schemas"]["Connection"]
export type Asked = components["responses"]["Asked"]["content"]["application/json"]
export type Staff = components["schemas"]["Staff"]
export type People = paths["/api/people"]["get"]["responses"][200]["content"]["application/json"]
export type Share = components["schemas"]["Share"]
export type MadeLink = components["responses"]["Link"]["content"]["application/json"]

/** An answer that says no, with words that can be shown. */
export class Refusal extends Error {
  constructor(
    readonly code: Refused["code"] | "offline" | "not_kept" | "no_answer",
    message: string,
    readonly field?: Refused["field"],
  ) {
    super(message)
  }
}

type Method = "get" | "post" | "patch" | "delete"
type Json<T> = T extends { content: { "application/json": infer J } } ? J : undefined
type Sent<O> = O extends { requestBody: infer B } ? Json<B> : undefined
type Place = { in?: Record<string, string>; query?: Record<string, string | undefined> }
type Answer<O> = O extends { responses: { 200: infer R } } ? Json<R> : undefined

/** Fills in the {names} of an address, and adds what is asked for. */
export function address(path: keyof paths, at: Place = {}) {
  const query = new URLSearchParams(Object.entries(at.query ?? {}).filter((e): e is [string, string] => !!e[1])).toString()
  return path.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(at.in?.[name] ?? "")) + (query && `?${query}`)
}

/** Asks our own server. The types come from docs/openapi/pesacast-server.yaml. */
export async function ask<P extends keyof paths, M extends Method & keyof paths[P]>(method: M, path: P, body?: Sent<paths[P][M]>, at?: Place): Promise<Answer<paths[P][M]>> {
  let response: Response
  let answer: unknown
  try {
    response = await fetch(address(path, at), {
      method: method.toUpperCase(),
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    answer = response.status === 204 ? undefined : await response.json()
  } catch {
    // No connection, or a proxy's own error page.
    throw new Refusal("offline", "Can’t reach your server. Check that it is running, then try again.")
  }
  if (response.ok) return answer as Answer<paths[P][M]>
  const no = answer as Refused
  throw new Refusal(no.code, no.code === "slow_down" ? `Too many tries. Try again in ${inWords(response.headers.get("Retry-After"))}.` : no.message, no.field)
}

function inWords(seconds: string | null) {
  const n = Number(seconds) || 60
  if (n > 90) return `${Math.ceil(n / 60)} minutes`
  return n === 1 ? "1 second" : `${n} seconds`
}
