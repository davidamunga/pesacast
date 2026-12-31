import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import type { Business, Payment, TillNumber } from "../../api"
import { Caution, Panel } from "../../components/frame"
import { Rings } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { kind, money, time, who } from "../../format"
import { numbers as numbersOf } from "../../payments"

/** From a new business to its first payment. */
export function First({ business, numbers, payment, connects, lately }: { business: Business; numbers: TillNumber[]; payment?: Payment; /** Whether they can add a number and connect its phone. */ connects: boolean; /** Whether they see only the last days. */ lately: boolean }) {
  // A command on the server can also add a number, and the server cannot tell us about that.
  useQuery({ ...numbersOf(business.id), refetchInterval: payment ? false : 5000 })
  if (payment) {
    return (
      <>
        <Panel>
          <Link to="/b/$business/payments/$payment" params={{ business: business.id, payment: payment.id }} className="grid justify-items-center px-5 py-10 text-center -outline-offset-3">
            <span className="text-green">
              <Rings size={64} />
            </span>
            <span className="mt-5 mb-1 [&>h1]:text-lg">
              <Title>Your first payment is here</Title>
            </span>
            <span className="text-4xl leading-tight font-semibold tracking-[-0.035em] wrap-anywhere">
              {payment.currency} {money(payment.amount)}
            </span>
            <span className="mt-2 font-medium wrap-anywhere">
              {who(payment)} · {time(payment.time)}
            </span>
            <span className="text-[13px] text-muted wrap-anywhere">
              {payment.number.name} · {payment.ref}{kind(payment)}
            </span>
          </Link>
        </Panel>
        <Caution />
      </>
    )
  }
  if (lately || (!connects && !numbers.some((n) => n.heard_at))) {
    return <Step title={lately ? "No payments in the last 7 days" : "No payments yet"} text="New ones show here as they arrive." rings />
  }
  const heard = numbers.find((n) => n.heard_at)
  if (heard) {
    return (
      <Step title={`${heard.name} is connected`} text="Its next payment will show here." rings />
    )
  }
  if (numbers[0]) {
    return (
      <Step
        title={`Set up the phone for ${numbers[0].name}`}
        text="This page changes when the phone’s test arrives."
        rings
      >
        <ButtonLink look="main">
          <Link to="/b/$business/numbers/$number/phone" params={{ business: business.id, number: numbers[0].id }}>
            Connect its phone
          </Link>
        </ButtonLink>
      </Step>
    )
  }
  if (!business.manage) return <Step title="No payments yet" text="Ask an owner to add a number." />
  return (
    <Step title="Connect a number" text="Payments show here once the phone that gets the M-PESA messages is connected.">
      <ButtonLink look="main">
        <Link to="/b/$business/numbers/new" params={{ business: business.id }}>
          Add number
        </Link>
      </ButtonLink>
    </Step>
  )
}

function Step({ title, text, rings, children }: { title: string; text: string; rings?: boolean; children?: ReactNode }) {
  return (
    <Panel>
      <div className="grid gap-4 p-5 sm:p-8">
        {rings && (
          <span className="text-green">
            <Rings size={48} waiting />
          </span>
        )}
        <div role="status" className="grid gap-1.5">
          <Title key={title}>{title}</Title>
          <p className="text-muted">{text}</p>
        </div>
        {children}
      </div>
    </Panel>
  )
}
