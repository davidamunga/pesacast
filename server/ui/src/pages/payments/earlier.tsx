import { useInfiniteQuery } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import type { components } from "../../api.gen"
import type { Payment } from "../../api"
import { Panel } from "../../components/frame"
import { Save } from "../../components/icons"
import { Rows } from "../../components/payment-rows"
import { Picker } from "../../components/ui/picker"
import { Segments } from "../../components/ui/segments"
import { dayName } from "../../format"
import { file, list, useDrawn, type Chosen, type Filter } from "../../payments"

const oneOf = (value: unknown, ...allowed: string[]) => value === undefined || allowed.includes(value as string)

export function isChosen(search: Record<string, unknown>): search is Chosen {
  return oneOf(search.show, "in", "out", "moved") && oneOf(search.account, "till", "mpesa") && oneOf(search.period, "week", "month") && (search.number === undefined || typeof search.number === "string")
}

const directions = [
  ["all", "All"],
  ["in", "In"],
  ["out", "Out"],
  ["moved", "Moved"],
] as const
const link = "inline-flex min-h-12 cursor-pointer items-center gap-2 rounded-md font-medium text-accent hover:underline"

/** Everything but the latest, newest first, with a heading for each day. */
export function Earlier({ business, latest, numbers, several, both, figures }: { business: string; latest?: Payment; numbers: components["schemas"]["Number"][]; several: boolean; both: boolean; figures: boolean }) {
  const { show, account, number } = useSearch({ from: "/b/$business" })
  const filter: Filter = { ...(show && { show }), ...(account && { account }), ...(number && { number }) }
  const go = useNavigate({ from: "/b/$business" })
  const pick = (change: Filter) => void go({ search: (old) => ({ ...old, ...change }), replace: true, resetScroll: false })
  const found = useInfiniteQuery(list(business, filter))

  const filtered = !!(show || account || number)
  // The latest is already above. In a filtered list its absence would look like a mistake.
  const payments = (found.data?.pages.flatMap((p) => p.payments) ?? []).filter((p) => filtered || p.id !== latest?.id)
  const days = byDay(payments)
  const first = days[0]
  // A settlement often comes right after the latest payment.
  const newer = !!first?.payments[0] && !!latest && first.payments[0].time > latest.time
  const heading = !first ? "Payments" : first.name === "Today" && !filtered && latest && !newer ? "Earlier today" : first.name

  return (
    <Panel label="Payments">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 py-3.5 pr-4 pl-5">
        <h2 className="text-xl leading-[1.3] font-semibold tracking-[-0.02em]">{heading}</h2>
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {figures && <Segments label="Show" items={directions} value={show ?? "all"} onPick={(v) => pick({ show: v === "all" ? undefined : v })} />}
          {several && (
            <Picker label="Number" items={[{ value: "", label: "All numbers" }, ...numbers.map((n) => ({ value: n.id, label: n.name }))]} value={number ?? ""} onPick={(v) => pick({ number: v || undefined })} />
          )}
        </div>
      </div>
      <div aria-busy={found.isPlaceholderData || undefined}>
        <Days key={`${show} ${account} ${number}`} business={business} days={days} several={several} both={both} ready={found.isSuccess && !found.isPlaceholderData} />
        {days.length === 0 && (
          <div className="border-t border-line px-5 py-4">
            <p className="py-1.5 text-muted">{filtered ? "No payments like this." : "Nothing before that."}</p>
            {filtered && (
              <button type="button" onClick={() => pick({ show: undefined, account: undefined, number: undefined })} className={link}>
                Clear filters
              </button>
            )}
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-5 border-t border-line px-5">
        {found.hasNextPage && (
          <button type="button" onClick={() => !found.isFetchingNextPage && void found.fetchNextPage()} className={link}>
            {found.isFetchingNextPage ? "Loading…" : found.isFetchNextPageError ? "Try again" : "Show more"}
          </button>
        )}
        {figures && <div className="ml-auto flex flex-wrap gap-x-5">
          <a href={file(business, filter, "today")} download className={link}>
            <Save />
            Export today
          </a>
          <a href={file(business, filter)} download className={link}>
            Export all
          </a>
        </div>}
      </div>
    </Panel>
  )
}

type OneDay = { name: string; payments: Payment[] }

function Days({ business, days, several, both, ready }: { business: string; days: OneDay[]; several: boolean; both: boolean; ready: boolean }) {
  const drawn = useDrawn(ready)
  return days.map((day, i) => (
    <div key={day.name} data-newest={(drawn && i === 0) || undefined}>
      {i > 0 && <h3 className="border-t border-line px-5 pt-4 pb-1.5 text-[13px] font-medium text-muted">{day.name}</h3>}
      <Rows business={business} payments={day.payments} named={several} both={both} />
    </div>
  ))
}

function byDay(payments: Payment[]) {
  const days: OneDay[] = []
  for (const p of payments) {
    const name = dayName(p.time)
    const last = days.at(-1)
    if (last?.name === name) last.payments.push(p)
    else days.push({ name, payments: [p] })
  }
  return days
}
