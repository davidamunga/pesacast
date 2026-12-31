import { Link } from "@tanstack/react-router"
import type { Payment, TillNumber, Totals } from "../../api"
import { Panel } from "../../components/frame"
import { Rings } from "../../components/icons"
import { accountName, count, dayName, kind, money, since, time, who } from "../../format"

/** The newest payment that came in, and today's total in each account for someone who sees totals. */
export function Latest({ business, payment: p, day, numbers, upTo }: { business: string; payment?: Payment; day?: Totals; numbers: TillNumber[]; upTo?: number }) {
  const offline = numbers.flatMap((n) => (n.phone_state?.offline ? [`${n.name} only until ${since(n.phone_state.heard_at)}`] : []))
  const that = p && dayName(p.time)
  // Only a shop without a till can do without the name.
  const named = (account: string) => (day?.accounts.length ?? 0) > 1 || account === "till"
  return (
    <Panel label="Latest payment">
      <div className="grid sm:flex">
        {p && (
          <div aria-live="polite" aria-atomic className="min-w-0 flex-1">
            <Link to="/b/$business/payments/$payment" params={{ business, payment: p.id }} className="flex gap-4 p-5 -outline-offset-3 hover:bg-fill/50">
              <span className="grid size-[52px] flex-none place-items-center rounded-[14px] bg-tint text-green">
                <Rings key={p.id} />
              </span>
              <span className="grid min-w-0">
                <span className="text-[13px] text-muted">
                  Latest payment · {that !== "Today" && `${that}, `}
                  {time(p.time)}
                </span>
                <span className="text-4xl leading-[1.2] font-semibold tracking-[-0.035em] max-[359px]:text-[28px]">
                  {/* It goes to the next line as a whole, and breaks only if it is wider than that. */}
                  {p.currency} <span className="inline-block max-w-full wrap-anywhere">{money(p.amount)}</span>
                </span>
                <span className="mt-1 font-medium wrap-anywhere">{who(p)}</span>
                <span className="text-[13px] text-muted wrap-anywhere">
                  {p.number.name} · {p.ref}{kind(p)}
                </span>
              </span>
            </Link>
          </div>
        )}
        {day && <div className={`px-5 py-4 sm:py-5 ${p ? "border-t border-line sm:w-[212px] sm:flex-none sm:border-t-0 sm:border-l" : ""}`}>
          <h2 className="text-[13px] text-muted">Received today</h2>
          <dl className="mt-1 flex flex-wrap gap-x-10 gap-y-3.5 sm:grid">
            {(day.accounts.length ? day.accounts : [{ account: day.account, received: 0, count: 0 }]).map((a) => (
              <div key={a.account} aria-live="polite" aria-atomic>
                <dt className={named(a.account) ? "text-sm font-medium" : "sr-only"}>{accountName(a.account)}</dt>
                <dd className="text-[22px] leading-[1.3] font-semibold tracking-[-0.02em]">
                  KES{" "}
                  <span key={a.received} className="new-total inline-block max-w-full wrap-anywhere">
                    {money(a.received)}
                  </span>
                </dd>
                <dd className="text-[13px] text-muted">
                  {count(a.count, "payment")}
                  {upTo !== undefined && `, up to ${time(upTo)}`}
                </dd>
              </div>
            ))}
          </dl>
          {offline.length > 0 && <p className="mt-2 text-[13px] font-medium text-warn wrap-anywhere">{offline.length > 2 ? `${offline.length} phones are offline` : offline.join(". ")}</p>}
          {day.accounts.length > 1 && <p className="mt-3 text-[13px] text-muted">M-PESA can include money you took out of the till.</p>}
        </div>}
      </div>
    </Panel>
  )
}
