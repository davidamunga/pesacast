import { useQuery } from "@tanstack/react-query"
import { Link, useCanGoBack, useParams, useRouter } from "@tanstack/react-router"
import { Refusal, type Business, type Payment } from "../api"
import { Caution, Fact, Panel, Up } from "../components/frame"
import { CopyButton } from "../components/copy"
import { Title } from "../components/page"
import { accountName, cameIn, dateAndTime, money, movedAs, notCounted, who } from "../format"
import { onePayment } from "../payments"
import { Trouble } from "./states"

const kinds: Record<string, string> = { sent: "Sent to", paid: "Paid to", withdrawn: "Withdrawn at", airtime: "Airtime for", fuliza: "Fuliza", deposited: "At", reversed: "Payment to", settlement_in: "From" }

export function OnePayment({ business }: { business: Business }) {
  const { payment: id } = useParams({ from: "/b/$business/payments/$payment" })
  const found = useQuery(onePayment(business.id, id))
  const { history } = useRouter()
  const canGoBack = useCanGoBack()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up><Link
        to="/b/$business"
        params={{ business: business.id }}
        // Back to the same place in the list, or to the same search.
        onClick={(e) => {
          if (!canGoBack || e.metaKey || e.ctrlKey || e.shiftKey) return
          e.preventDefault()
          history.back()
        }}
      >
        Payments
      </Link></Up>
      {found.data ? (
        <Details payment={found.data} />
      ) : found.error instanceof Refusal && found.error.code === "not_found" ? (
        <Title>This payment does not exist</Title>
      ) : found.error ? (
        <>
          <Title unseen>Payment</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading payment" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

function Details({ payment: p }: { payment: Payment }) {
  const amount = `${p.currency} ${money(p.amount)}`
  return (
    <>
      <div className="grid gap-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 [&>h1]:text-3xl [&>h1]:wrap-anywhere">
          <Title>{amount}</Title>
          <span className={`rounded-md px-2 py-0.5 text-[13px] font-medium ${cameIn(p) ? "bg-tint text-green" : "bg-fill text-muted"}`}>{cameIn(p) ? "Message received" : (movedAs(p) ?? "Money out")}</span>
        </div>
        {/* "Settled to head office" has already said where to. */}
        {p.direction !== "settlement_out" && <p className="text-muted wrap-anywhere">
          {cameIn(p) ? "From" : p.account === "till" && p.direction === "withdrawn" ? "To" : (kinds[p.direction] ?? "To")} {who(p)}
        </p>}
      </div>
      <Panel>
        <dl>
          <Fact name="M-PESA code">
            <span className="inline-flex flex-wrap items-center justify-end gap-x-3">
              {p.ref}
              <CopyButton what="M-PESA code" text={p.ref} />
            </span>
          </Fact>
          <Fact name={cameIn(p) ? "Received" : "Time"}>{dateAndTime(p.time)}</Fact>
          <Fact name="Number">{p.number.name}</Fact>
          <Fact name="Account">{accountName(p.account)}</Fact>
          {!!p.cost && <Fact name="Fee">{`${p.currency} ${money(p.cost)}`}</Fact>}
          {p.balance !== undefined && <Fact name="Balance after">{`${p.currency} ${money(p.balance)}`}</Fact>}
        </dl>
      </Panel>
      {notCounted(p) && <p className="px-1 text-[13px] text-muted">{notCounted(p)}</p>}
      {cameIn(p) && <Caution />}
    </>
  )
}
