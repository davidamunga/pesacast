import { QueryCache, QueryClient, queryOptions } from "@tanstack/react-query"
import { ask, Refusal, type Session } from "./api"

export const session = queryOptions({ queryKey: ["session"], queryFn: () => ask("get", "/api/session") as Promise<Session> })
export const businesses = queryOptions({ queryKey: ["businesses"], queryFn: () => ask("get", "/api/businesses") })

export const devices = queryOptions({ queryKey: ["devices"], queryFn: () => ask("get", "/api/account/devices") })

export const signInWith = queryOptions({ queryKey: ["sign-in"], queryFn: () => ask("get", "/api/account/sign-in") })

/** Set after someone signed in with a recovery code, until they did something about it. */
export const usedRecoveryCode = queryOptions({ queryKey: ["used-recovery-code"], queryFn: () => false, staleTime: Infinity })

/** A code from the app has six digits. */
export const isRecoveryCode = (code = "") => code.replace(/[\s-]/g, "").length > 6

export const settings = queryOptions({ queryKey: ["settings"], queryFn: () => ask("get", "/api/settings") })

export const messages = queryOptions({ queryKey: ["messages"], queryFn: () => ask("get", "/api/settings/messages") })

export const people = queryOptions({ queryKey: ["people"], queryFn: () => ask("get", "/api/people") })

export const queries = new QueryClient({
  // Signed out somewhere else or after a long time, or an owner now wants more than a password: look again, and the page follows.
  queryCache: new QueryCache({
    onError: (error) => {
      if (error instanceof Refusal && (error.code === "signed_out" || error.code === "set_up_first")) void queries.invalidateQueries(session)
    },
  }),
  defaultOptions: { queries: { retry: (count, error) => count < 2 && error instanceof Refusal && (error.code === "offline" || error.code === "failed") } },
})

/** Call after the server says someone is signed in. It checks that the browser kept the cookie. */
export async function enter() {
  forget()
  const now = await queries.fetchQuery({ ...session, staleTime: 0 })
  if (now.state !== "signed_in") {
    throw new Refusal("not_kept", "Your browser did not keep you signed in. Allow cookies for this address, and open it with https://.")
  }
}

export async function leave() {
  await ask("delete", "/api/session")
  await queries.fetchQuery({ ...session, staleTime: 0 })
  forget()
}

/** Payments must not stay behind for the next person. A sign-in can also end by itself. */
function forget() {
  queries.removeQueries({ predicate: (q) => q.queryKey[0] !== session.queryKey[0] })
}
