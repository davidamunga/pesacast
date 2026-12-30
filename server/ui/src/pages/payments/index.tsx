import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { useNavigate, useRouterState, useSearch as useChosen } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import type { Business } from "../../api"
import { Caution, Panel } from "../../components/frame"
import { Again } from "../../components/icons"
import { Title } from "../../components/page"
import { SearchBox } from "../../components/ui/search-box"
import { Segments } from "../../components/ui/segments"
import { list, numbers, totals, useDrawn, useLive } from "../../payments"
import { StoppedWebhooks } from "../integrations/stopped"
import { Trouble } from "../states"
import { Day } from "./day"
import { Earlier } from "./earlier"
import { First } from "./first"
import { Found } from "./found"
import { Latest } from "./latest"

export type { Chosen } from "../../payments"
export { isChosen } from "./earlier"

const accounts = [["both", "Both"], ["till", "Till"], ["mpesa", "M-PESA"]] as const

export function Payments({ business }: { business: Business }) {
  const connected = useLive(business.id)
  const newest = useInfiniteQuery(list(business.id, {}))
  const day = useQuery(totals(business.id, "today"))
  const till = useQuery(numbers(business.id))
  const [typed, type, asked] = useSearch()
  const { account } = useChosen({ from: "/b/$business" })
  const go = useNavigate({ from: "/b/$business" })

  const page = newest.data?.pages[0]
  const ready = page && day.data && till.data
  const drawn = useDrawn(!!ready)

  if (!ready) {
    const error = newest.error ?? day.error ?? till.error
    return error ? (
      <main className="grid gap-5">
        <Title unseen>Payments</Title>
        <Trouble error={error} again={() => void Promise.all([newest.refetch(), day.refetch(), till.refetch()])} />
      </main>
    ) : (
      <Loading />
    )
  }

  const lost = !connected && (
    <Panel>
      <div role="status" className="flex items-center gap-4 p-4">
        <span className="grid size-11 flex-none place-items-center rounded-xl bg-fill text-muted">
          <Again />
        </span>
        <span>
          <span className="block font-semibold">Reconnecting…</span>
          <span className="block text-[13px] text-muted">New payments will show when you’re back online.</span>
        </span>
      </div>
    </Panel>
  )

  if (page.payments.length === 0 || (page.payments.length === 1 && page.payments[0]?.direction === "received")) {
    return (
      <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
        {lost}
        <First business={business} numbers={till.data} payment={page.payments[0]} />
      </main>
    )
  }

  const several = till.data.length > 1 || new Set(day.data.numbers.map((n) => n.id)).size > 1
  const both = day.data.accounts.length > 1 || new Set(page.payments.map((p) => p.account)).size > 1
  return (
    <main data-drawn={drawn || undefined} className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Title unseen>Payments</Title>
      <SearchBox label="Search by code, name or amount" value={typed} onType={type} />
      {lost}
      {asked ? (
        <Found business={business.id} text={asked} several={several} clear={() => type("")} />
      ) : (
        <>
          <StoppedWebhooks business={business.id} />
          <Latest business={business.id} day={day.data} upTo={connected ? undefined : day.dataUpdatedAt} />
          {/* It is about everything below it. */}
          {(both || account) && (
            <div>
              <Segments label="Account" items={accounts} value={account ?? "both"} onPick={(v) => void go({ search: (old) => ({ ...old, account: v === "both" ? undefined : v }), replace: true, resetScroll: false })} />
            </div>
          )}
          <Earlier business={business.id} latest={day.data.latest} numbers={till.data} several={several} both={both} />
          <Day business={business.id} stale={!connected} several={several} />
        </>
      )}
      <Caution />
    </main>
  )
}

/** What is typed, how to change it, and what to look for once the typing pauses. Going back from a payment brings it back. */
function useSearch() {
  const kept = useRouterState({ select: (s) => s.location.state.search ?? "" })
  const [typed, setTyped] = useState(kept)
  const go = useNavigate()
  const wanted = typed.trim()
  useEffect(() => {
    if (wanted === kept) return
    const timer = setTimeout(() => void go({ to: ".", search: true, state: { search: wanted }, replace: true, resetScroll: false }), wanted ? 250 : 0)
    return () => clearTimeout(timer)
  }, [wanted, kept, go])
  return [typed, setTyped, wanted && kept] as const
}

function Loading() {
  return (
    <main role="status" aria-label="Loading payments" className="grid gap-5">
      <div className="bone h-12 rounded-[14px]" />
      <Panel>
        <div className="flex h-[132px] gap-4 p-5">
          <div className="bone size-[52px]" />
          <div className="grid content-start gap-2.5">
            <div className="bone h-3 w-32" />
            <div className="bone h-8 w-44" />
            <div className="bone h-3 w-28" />
          </div>
        </div>
      </Panel>
      <Panel>
        <div className="h-[72px]" />
        {[150, 120, 180, 130, 160].map((width) => (
          <div key={width} className="flex h-[65px] items-center justify-between border-t border-line px-5">
            <div className="grid gap-2.5">
              <div className="bone h-3" style={{ width }} />
              <div className="bone h-2.5 w-36" />
            </div>
            <div className="bone h-3 w-14" />
          </div>
        ))}
      </Panel>
    </main>
  )
}
