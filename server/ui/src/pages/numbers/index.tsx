import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { Business, TillNumber } from "../../api"
import { Heading, Line, Lines, Said } from "../../components/frame"
import { Both } from "../../components/both"
import { Battery, Mail, Next, Phone, Plus, Warning } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { numbers, totals, useLive } from "../../payments"
import { phoneLine, phoneTrouble } from "../../phones"
import { Trouble } from "../states"

const icons = { offline: <Warning />, messages: <Mail />, battery: <Battery /> }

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
            {all.data.map((n) => {
              const trouble = phoneTrouble(n.phone_state)
              return <li key={n.id}>
                <Link to="/b/$business/numbers/$number" params={{ business, number: n.id }} className="block -outline-offset-3 hover:bg-fill/50">
                  <Line wide warn={!!trouble} icon={trouble ? icons[trouble] : <Phone />} title={n.name} text={<span className={trouble && "font-medium text-warn"}>{phoneLine(n) ?? n.phone}</span>}>
                    <span className="ml-auto flex flex-none items-center gap-3">
                      {n.heard_at ? <Both till={received(n, "till")} mpesa={received(n, "mpesa")} named={tills} /> : <span className="rounded-md bg-fill px-2 py-0.5 text-[13px] font-medium text-muted">{manage ? "Connect phone" : "Not connected"}</span>}
                      <span className="text-muted">
                        <Next />
                      </span>
                    </span>
                  </Line>
                </Link>
              </li>
            })}
          </Lines>
        )
      ) : error ? (
        <Trouble error={error} again={() => void Promise.all([all.refetch(), today.refetch()])} />
      ) : (
        <div role="status" aria-label="Loading numbers" className="wait bone h-36 rounded-2xl" />
      )}
      {all.data?.some((n) => n.phone_state) && <p className="px-1 text-[13px] text-muted">Each phone makes contact every 15 minutes, also when no payment arrives. After 45 minutes without contact, it shows as offline.</p>}
      <p className="px-1 text-[13px] text-muted">Each phone covers one number, because M-PESA messages don’t say which number was paid. Till and M-PESA payments on one phone are shown apart. Two tills on one phone are shown as one.</p>
    </main>
  )
}
