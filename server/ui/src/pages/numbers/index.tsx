import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { Business, TillNumber } from "../../api"
import { Heading, Line, Lines, Said } from "../../components/frame"
import { Both } from "../../components/both"
import { Next, Phone, Plus } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { lastContact } from "../../format"
import { numbers, totals, useLive } from "../../payments"
import { Trouble } from "../states"

export function Numbers({ business: { id: business, manage } }: { business: Business }) {
  useLive(business)
  const all = useQuery(numbers(business))
  const today = useQuery(totals(business, "today"))
  const error = all.error ?? today.error
  const received = (n: TillNumber, account: string) => today.data?.numbers.find((t) => t.id === n.id && t.account === account)?.received ?? 0
  const tills = !!today.data?.numbers.some((t) => t.account === "till")
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Said />
      <Heading title="Numbers" text={all.data?.length === 0 ? manage ? "None yet. Add the first one to see its payments." : "None yet." : "Received today, in KES."}>
        {manage && (
          <ButtonLink look="main" size="small">
            <Link to="/b/$business/numbers/new" params={{ business }}>
              <Plus />
              Add number
            </Link>
          </ButtonLink>
        )}
      </Heading>
      {all.data && today.data ? (
        all.data.length > 0 && (
          <Lines label="Numbers">
            {all.data.map((n) => (
              <li key={n.id}>
                <Link to="/b/$business/numbers/$number" params={{ business, number: n.id }} className="block -outline-offset-3 hover:bg-fill/50">
                  <Line wide icon={<Phone />} title={n.name} text={n.heard_at ? `Last contact ${lastContact(n.heard_at)}` : n.phone}>
                    <span className="ml-auto flex flex-none items-center gap-3">
                      {n.heard_at ? <Both till={received(n, "till")} mpesa={received(n, "mpesa")} named={tills} /> : <span className="rounded-md bg-fill px-2 py-0.5 text-[13px] font-medium text-muted">{manage ? "Connect phone" : "Not connected"}</span>}
                      <span className="text-muted">
                        <Next />
                      </span>
                    </span>
                  </Line>
                </Link>
              </li>
            ))}
          </Lines>
        )
      ) : error ? (
        <Trouble error={error} again={() => void Promise.all([all.refetch(), today.refetch()])} />
      ) : (
        <div role="status" aria-label="Loading numbers" className="wait bone h-36 rounded-2xl" />
      )}
      <p className="px-1 text-[13px] text-muted">Each phone covers one number, because M-PESA messages don’t say which number was paid. Till and M-PESA payments on one phone are shown apart. Two tills on one phone are shown as one.</p>
    </main>
  )
}
