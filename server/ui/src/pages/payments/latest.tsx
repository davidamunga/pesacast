import { Link } from "@tanstack/react-router"
import type { Totals } from "../../api"
import { Panel } from "../../components/frame"
import { Rings } from "../../components/icons"
import { count, dayName, money, time, who } from "../../format"

/** The newest payment that came in, and today's total. */
export function Latest({ business, day, upTo }: { business: string; day: Totals; upTo?: number }) {
  const p = day.latest
  const that = p && dayName(p.time)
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
                <span className="text-4xl leading-[1.2] font-semibold tracking-[-0.035em] wrap-anywhere">
                  {p.currency} {money(p.amount)}
                </span>
                <span className="mt-1 font-medium wrap-anywhere">{who(p)}</span>
                <span className="text-[13px] text-muted wrap-anywhere">
                  {p.number.name} · {p.ref}
                </span>
              </span>
            </Link>
          </div>
        )}
        <div className={`px-5 py-4 sm:py-5 ${p ? "border-t border-line sm:w-[212px] sm:flex-none sm:border-t-0 sm:border-l" : ""}`}>
          <h2 className="text-[13px] text-muted">Received today</h2>
          <p className="mt-1 text-[22px] leading-[1.3] font-semibold tracking-[-0.02em]">
            KES{" "}
            <span key={day.received} className="new-total inline-block">
              {money(day.received)}
            </span>
          </p>
          <p className="mt-1 text-[13px] text-muted">
            {count(day.count, "payment")}
            {upTo !== undefined && `, up to ${time(upTo)}`}
          </p>
        </div>
      </div>
    </Panel>
  )
}
