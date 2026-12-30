import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import type { Totals } from "../../api"
import { Panel } from "../../components/frame"
import { Segments } from "../../components/ui/segments"
import { accountName, count, daysAgo, money, time, weekdayName } from "../../format"
import { totals, type Period } from "../../payments"

const hourName = (h: number) => `${h % 12 || 12} ${h < 12 ? "AM" : "PM"}`
const hourNow = (at: number) => new Date(at + 3 * 60 * 60 * 1000).getUTCHours() // Kenya
const periods = [["today", "Today"], ["week", "7 days"], ["month", "30 days"]] as const

type Bar = { name: string; label?: string; now?: boolean; sum: number; before: number }

/** What came in today or lately, against the time before, and by number. Each account has a chart of its own. */
export function Day({ business, stale, several }: { business: string; stale: boolean; several: boolean }) {
  const { period = "today", account } = useSearch({ from: "/b/$business" })
  const go = useNavigate({ from: "/b/$business" })
  const { data: day, error, isPlaceholderData } = useQuery({ ...totals(business, period, account), placeholderData: keepPreviousData })
  const accounts = account ? [account] : day?.accounts.length ? day.accounts.map((a) => a.account) : day ? [day.account] : []
  return (
    <Panel label="Received over time">
      <div className="px-5 pt-4 pb-5">
        <Segments label="Period" items={periods} value={period} onPick={(v) => void go({ search: (old) => ({ ...old, period: v === "today" ? undefined : v }), replace: true, resetScroll: false })} />
        {error && isPlaceholderData && <p role="alert" className="pt-5">This could not be shown. Try again in a moment.</p>}
      </div>
      {!(error && isPlaceholderData) &&
        accounts.map((one, i) => (
          // The first answer is already about one of them.
          <Account key={one} business={business} period={period} account={!account && one === day?.account ? undefined : one} stale={stale} several={several} named={accounts.length > 1 || !!account || one === "till"} line={i > 0} />
        ))}
    </Panel>
  )
}

function Account({ business, period, account, stale, several, named, line }: { business: string; period: Period; account?: string; stale: boolean; several: boolean; named: boolean; line: boolean }) {
  const { data: day, dataUpdatedAt: at, error, isPlaceholderData } = useQuery({ ...totals(business, period, account), placeholderData: keepPreviousData })
  const by = day?.numbers.filter((n) => n.account === day.account) ?? []
  return (
    <div className={line ? "border-t border-line pt-5" : ""}>
      <div className="grid gap-5 px-5 pb-5">
        {error && (isPlaceholderData || !day) ? <p role="alert">This could not be shown. Try again in a moment.</p> : day ? <Chart day={day} at={at} stale={stale} name={named ? accountName(day.account) : undefined} /> : <div role="status" aria-label="Loading" className="wait bone h-56" />}
      </div>
      {several && day && by.length > 0 && (
        <ul aria-label={named ? `${accountName(day.account)} by number` : "By number"}>
          {by.map((n) => (
            <li key={n.id} className="flex min-h-12 items-center gap-3.5 border-t border-line px-5 py-2">
              <span className="min-w-0 flex-1 wrap-anywhere">{n.name}</span>
              <span aria-hidden className="hidden h-1.5 w-[150px] flex-none overflow-hidden rounded-full bg-track sm:block">
                <span className="block h-full rounded-full bg-bar" style={{ width: `${(n.received / Math.max(...by.map((m) => m.received), 1)) * 100}%` }} />
              </span>
              <span className="min-w-16 text-right font-semibold">{money(n.received)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function Chart({ day, at, stale, name }: { day: Totals; at: number; stale: boolean; name?: string }) {
  // The answer says which period it is, so the old one stays right until the new one is here.
  const days = day.sums.length === 24 ? 0 : day.sums.length
  const bars = days ? byDay(day, at) : byHour(day, at)
  const most = Math.max(...day.sums, ...day.before)
  const { top, step } = scale(most)
  const lines = Array.from({ length: Math.round(top / step) + 1 }, (_, i) => i * step)
  const last = days ? `the ${days} days before` : `last ${weekdayName(at)}`
  const gap = days > 7 ? "gap-0.5 sm:gap-1" : "gap-1 sm:gap-2.5"
  return (
    <>
      <div aria-live="polite" aria-atomic>
        <h2 className="text-xl leading-[1.3] font-semibold tracking-[-0.02em]">{name && `${name} · `}KES {money(day.received)}</h2>
        <p className="text-[13px] text-muted">
          {count(day.accounts.find((a) => a.account === day.account)?.count ?? 0, "payment")}
          {stale ? `, up to ${time(at)}` : compared(day, days ? last : `this time ${last}`)}
        </p>
      </div>
      {most > 0 && (
        <div>
          <div aria-hidden className="flex gap-4 text-[13px] text-muted">
            <span className="flex items-center gap-1.5">
              <span className="size-2.5 rounded-[3px] bg-bar" />
              {days ? `Last ${days} days` : "Today"}
            </span>
            <span className="flex items-center gap-1.5">
              <span className="h-0.5 w-3 bg-edge" />
              {last.replace(/^./, (c) => c.toUpperCase())}
            </span>
          </div>
          <div className="relative mt-4 pl-9">
            <div aria-hidden className="absolute inset-0">
              {lines.map((n) => (
                <span key={n} className="absolute inset-x-0" style={{ bottom: `${(n / top) * 100}%` }}>
                  <span className="absolute inset-x-0 left-9 h-px bg-line" />
                  <span className="absolute -bottom-2 left-0 text-xs leading-4 text-muted">{short(n)}</span>
                </span>
              ))}
            </div>
            <ol aria-label={`${name ? `${name}: r` : "R"}eceived each ${days ? "day" : "hour"}`} className={`relative flex h-[120px] ${gap}`}>
              {bars.map((b) => (
                <li key={b.name} className="relative flex min-w-0 flex-1 items-end">
                  <span className="sr-only">
                    {b.name}: KES {money(b.sum)}, {days ? `${days} days earlier` : last} KES {money(b.before)}
                  </span>
                  {!!b.sum && <span aria-hidden className="min-h-0.5 w-full rounded-t bg-bar" style={{ height: `${(b.sum / top) * 100}%` }} />}
                  {!!b.before && <span aria-hidden className="absolute inset-x-0 h-0.5 rounded-[1px] bg-edge shadow-[0_0_0_1px_var(--card)]" style={{ bottom: `${(b.before / top) * 100}%` }} />}
                </li>
              ))}
            </ol>
          </div>
          <div aria-hidden className={`mt-2 flex pl-9 text-xs text-muted ${gap}`}>
            {bars.map((b) => (
              <span key={b.name} className="flex min-w-0 flex-1 justify-center whitespace-nowrap last:[&:has(b)]:justify-end">
                {b.now ? <b className="font-semibold text-ink">{b.label}</b> : b.label}
              </span>
            ))}
          </div>
        </div>
      )}
    </>
  )
}

function byHour({ sums, before }: Totals, at: number): Bar[] {
  const busy = [...sums.keys()].filter((h) => sums[h] || before[h])
  const now = hourNow(at)
  // A shop's day, and more if money came earlier or later.
  const from = Math.min(8, now, ...busy)
  const to = Math.max(20, now, ...busy)
  return Array.from({ length: to - from + 1 }, (_, i) => {
    const h = from + i
    const label = h === now ? "Now" : i % 4 === 0 && Math.abs(h - now) > 2 ? hourName(h) : undefined
    return { name: hourName(h), label, now: h === now, sum: sums[h] ?? 0, before: before[h] ?? 0 }
  })
}

function byDay({ sums, before }: Totals, at: number): Bar[] {
  return sums.map((sum, i) => {
    const ago = sums.length - 1 - i
    const date = daysAgo(ago, at, "date")
    const label = sums.length === 7 ? daysAgo(ago, at, "weekday") : ago % 7 === 0 && ago < 28 ? date : undefined
    return { name: date, label: ago === 0 && sums.length === 7 ? "Today" : label, now: ago === 0, sum, before: before[i] ?? 0 }
  })
}

function compared({ received, before_so_far: before }: Totals, last: string) {
  if (!before) return ""
  const change = Math.round((received / before - 1) * 100)
  if (change === 0) return `, the same as ${last}`
  return `, ${change > 0 ? "up" : "down"} ${Math.abs(change).toLocaleString("en-US")}% on ${last}`
}

/** A round top with two to four lines below it. */
function scale(most: number) {
  const size = 10 ** Math.floor(Math.log10(Math.max(most, 1) / 2))
  const step = ([1, 2, 5, 10].find((n) => n * size * 3 >= most) ?? 10) * size
  return { step, top: Math.max(1, Math.ceil(most / step)) * step }
}

const short = (cents: number) => (cents / 100).toLocaleString("en-US", { notation: "compact", maximumFractionDigits: 1 }).toLowerCase()
