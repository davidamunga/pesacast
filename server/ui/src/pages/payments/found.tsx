import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Fact, Panel } from "../../components/frame"
import { Check } from "../../components/icons"
import { Rows } from "../../components/payment-rows"
import { Button, ButtonLink } from "../../components/ui/button"
import { accountName, count, dayName, money, time, who } from "../../format"
import { exact, looksLikeCode, search } from "../../payments"
import { Trouble } from "../states"

export function Found({ business, text, several, clear }: { business: string; text: string; several: boolean; clear: () => void }) {
  const found = useQuery(search(business, text))
  if (!found.data) {
    if (found.error) return <Trouble error={found.error} again={() => void found.refetch()} />
    return <div role="status" aria-label="Searching" className="wait bone h-24 rounded-2xl" />
  }
  const { payments, more } = found.data
  const one = exact(payments, text)
  if (one) {
    return (
      <Panel label="Search">
        <div role="status" className="flex items-center gap-4 p-5">
          <span className="grid size-[52px] flex-none place-items-center rounded-[14px] bg-tint text-green">
            <Check size={26} />
          </span>
          <div className="min-w-0">
            <h2 className="font-semibold text-green">Message received</h2>
            <p className="text-3xl leading-tight font-semibold tracking-[-0.03em] wrap-anywhere">
              {one.currency} {money(one.amount)}
            </p>
          </div>
        </div>
        <dl className="border-t border-line">
          <Fact name="From">{who(one)}</Fact>
          <Fact name="M-PESA code">{one.ref}</Fact>
          <Fact name="Time">
            {dayName(one.time)}, {time(one.time)}
          </Fact>
          <Fact name="Number">{one.number.name}</Fact>
          <Fact name="Account">{accountName(one.account)}</Fact>
        </dl>
        <div className="flex border-t border-line px-5 py-4 sm:[&>*]:w-auto">
          <ButtonLink>
            <Link to="/b/$business/payments/$payment" params={{ business, payment: one.id }}>
              View payment
            </Link>
          </ButtonLink>
        </div>
      </Panel>
    )
  }
  if (payments.length === 0) {
    return (
      <Panel label="Search">
        <div className="grid gap-4 p-5">
          <div role="status">
            <h2 className="text-lg font-semibold">No payment found</h2>
            <p className="text-muted wrap-anywhere">
              {looksLikeCode(text) ? `${text.toUpperCase()} hasn’t arrived. Wait for it before you hand over the goods.` : `Nothing matches “${text}”. Try the M-PESA code.`}
            </p>
          </div>
          <div className="flex sm:[&>*]:w-auto">
            <Button look="plain" onClick={clear}>
              Clear search
            </Button>
          </div>
        </div>
      </Panel>
    )
  }
  return (
    <Panel label="Search">
      <div role="status" className="px-5 py-3.5">
        <h2 className="text-xl leading-[1.3] font-semibold tracking-[-0.02em]">{more ? `The newest ${payments.length}` : count(payments.length, "payment")}</h2>
      </div>
      <Rows business={business} payments={payments} named={several} both={new Set(payments.map((p) => p.account)).size > 1} dated />
    </Panel>
  )
}
