import { Link } from "@tanstack/react-router"
import type { Payment } from "../api"
import { cameIn, dayName, kind, signed, time, who } from "../format"

/** The number is named only if there is more than one to tell apart. */
export function Rows({ business, payments, named, both, dated }: { business: string; payments: Payment[]; named: boolean; both?: boolean; dated?: boolean }) {
  return (
    <ul>
      {payments.map((p) => (
        <li key={p.id} data-in={cameIn(p) || undefined} className="row">
          <Link
            to="/b/$business/payments/$payment"
            params={{ business, payment: p.id }}
            className="flex items-center gap-4 border-t border-line px-5 py-2.5 -outline-offset-3 hover:bg-fill/50"
          >
            <span className="grid min-w-0 flex-1">
              <span className="font-medium wrap-anywhere">{who(p)}</span>
              <span className="text-[13px] text-muted wrap-anywhere">
                {dated && `${dayName(p.time)}, `}
                {time(p.time)} · {p.ref}
                {kind(p, both)}
              </span>
            </span>
            <span className={`grid max-w-[45%] text-right text-base font-semibold ${cameIn(p) ? "" : "text-muted"}`}>
              {signed(p)}
              {named && <span className="truncate text-[13px] font-normal text-muted">{p.number.name}</span>}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  )
}
