import { infiniteQueryOptions, keepPreviousData, queryOptions } from "@tanstack/react-query"
import { useEffect, useState } from "react"
import { address, ask, type AlertResult, type AlertToTry, type Payment, type Webhook } from "./api"
import { businesses, queries, session } from "./session"

export type Filter = { show?: "in" | "out" | "moved"; account?: string; number?: string }

export type Period = "today" | "week" | "month"

/** What is chosen on the page of payments. It is in the address, so it is still there after you go back. */
export type Chosen = Filter & { period?: Period }

const minute = 60_000
const all = (business: string) => ["business", business]

// "Today" ends at midnight and "so far" moves on, also when nothing arrives.
export const totals = (business: string, period: Period, account?: string) =>
  queryOptions({
    queryKey: [...all(business), "totals", period, account],
    queryFn: () => ask("get", "/api/businesses/{business}/totals", undefined, { in: { business }, query: { period, account } }),
    refetchInterval: 5 * minute,
  })

// No news is what makes a phone offline, so nothing tells an open page about it.
export const numbers = (business: string) =>
  queryOptions({ queryKey: [...all(business), "numbers"], queryFn: () => ask("get", "/api/businesses/{business}/numbers", undefined, { in: { business } }), refetchInterval: minute })

export const oneNumber = (business: string, number: string) =>
  queryOptions({ queryKey: [...all(business), "number", number], queryFn: () => ask("get", "/api/businesses/{business}/numbers/{number}", undefined, { in: { business, number } }), refetchInterval: minute })

// An open page hears about a payment that arrives, but not about one that was sent on.
export const integrations = (business: string) =>
  queryOptions({ queryKey: [...all(business), "integrations"], queryFn: () => ask("get", "/api/businesses/{business}/integrations", undefined, { in: { business } }), refetchInterval: minute })

/** How soon to look again at a webhook that has something to send. */
export const whileSending = (w: Webhook, waiting = w.waiting > 0) => (!waiting || w.paused ? minute : w.problem ? 10_000 : 2_000)

export const oneWebhook = (business: string, webhook: string) =>
  queryOptions({ queryKey: [...all(business), "webhook", webhook], queryFn: () => ask("get", "/api/businesses/{business}/webhooks/{webhook}", undefined, { in: { business, webhook } }), refetchInterval: (q) => q.state.data && whileSending(q.state.data) })

export const deliveries = (business: string, webhook: string, show?: "failed") =>
  queryOptions({ queryKey: [...all(business), "deliveries", webhook, show], queryFn: () => ask("get", "/api/businesses/{business}/webhooks/{webhook}/deliveries", undefined, { in: { business, webhook }, query: { show } }), placeholderData: keepPreviousData })

// As with webhooks, nothing tells an open page that a message went out.
export const alerts = (business: string) =>
  queryOptions({ queryKey: [...all(business), "alerts"], queryFn: () => ask("get", "/api/businesses/{business}/alerts", undefined, { in: { business } }), refetchInterval: minute })

const going = (r: AlertResult) => r.messages.some((m) => m.state === "waiting" || m.state === "sending")

export const alertResults = (business: string, alert: string, show?: "problems") =>
  queryOptions({
    queryKey: [...all(business), "results", alert, show],
    queryFn: () => ask("get", "/api/businesses/{business}/alerts/{alert}/results", undefined, { in: { business, alert }, query: { show } }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (q.state.data?.some(going) ? 3_000 : minute),
  })

/** What an alert would have done. It sends nothing. */
export const tryAlert = (business: string, form?: AlertToTry) =>
  queryOptions({
    queryKey: [...all(business), "try", form],
    queryFn: () => ask("post", "/api/businesses/{business}/alerts/try", form, { in: { business } }),
    enabled: !!form,
    placeholderData: keepPreviousData,
    staleTime: minute,
    gcTime: minute,
  })

/** Call after a change to a business or its numbers. The list of businesses counts them. */
export const changed = (business: string) => Promise.all([queries.invalidateQueries({ queryKey: all(business) }), queries.invalidateQueries(businesses)])

export const list = (business: string, filter: Filter) =>
  infiniteQueryOptions({
    queryKey: [...all(business), "payments", filter],
    queryFn: ({ pageParam }) => ask("get", "/api/businesses/{business}/payments", undefined, { in: { business }, query: { ...filter, before: pageParam } }),
    initialPageParam: "",
    getNextPageParam: (last) => (last.more ? last.payments.at(-1)?.id : undefined),
    placeholderData: keepPreviousData,
  })

export const onePayment = (business: string, payment: string) =>
  queryOptions({ queryKey: [...all(business), "payment", payment], queryFn: () => ask("get", "/api/businesses/{business}/payments/{payment}", undefined, { in: { business, payment } }) })

export const search = (business: string, text: string) =>
  queryOptions({ queryKey: [...all(business), "search", text], queryFn: () => ask("post", "/api/businesses/{business}/payments/search", { text }, { in: { business } }), gcTime: minute })

export const file = (business: string, filter: Filter, day?: "today") => address("/api/businesses/{business}/payments.csv", { in: { business }, query: { ...filter, day } })

/** True a moment after the first drawing, so that only what comes later moves. */
export function useDrawn(ready: boolean) {
  const [drawn, setDrawn] = useState(false)
  useEffect(() => {
    if (!ready) return
    const timer = setTimeout(() => setDrawn(true), 100)
    return () => clearTimeout(timer)
  }, [ready])
  return drawn
}

/** Keeps a business's payments up to date. It says false once the connection has been gone for a moment. */
export function useLive(business: string) {
  const [connected, setConnected] = useState(true)
  useEffect(() => {
    let stream: EventSource
    let soon: ReturnType<typeof setTimeout> | undefined
    let again: ReturnType<typeof setTimeout> | undefined
    // It also hears when what you can see was changed.
    const you = () => {
      void queries.invalidateQueries(session)
      void queries.invalidateQueries(businesses)
    }
    const refresh = () => {
      void queries.invalidateQueries({ queryKey: all(business) })
      you()
    }
    const open = () => {
      stream = new EventSource(address("/api/businesses/{business}/live", { in: { business } }))
      stream.addEventListener("changed", refresh)
      stream.onopen = () => {
        clearTimeout(soon)
        soon = undefined
        setConnected(true)
        refresh() // for what arrived while nobody listened
      }
      stream.onerror = () => {
        soon ??= setTimeout(() => setConnected(false), 3000) // a short break is not worth a word
        if (stream.readyState !== EventSource.CLOSED) return // the browser tries again by itself
        you() // it was refused: perhaps signed out
        again = setTimeout(open, 5000)
      }
    }
    open()
    return () => {
      stream.close()
      clearTimeout(soon)
      clearTimeout(again)
    }
  }, [business])
  return connected
}

/** M-PESA codes are ten letters and digits. */
export const looksLikeCode = (text: string) => /^(?=.*\d)(?=.*[a-z])[a-z\d]{10}$/i.test(text)

/** The payment that a whole code stands for, if it came in and there is only one. */
export function exact(found: Payment[], text: string) {
  const same = found.filter((p) => p.ref.toLowerCase() === text.toLowerCase())
  return same.length === 1 && same[0]?.direction === "received" ? same[0] : undefined
}
