import { useQuery } from "@tanstack/react-query"
import { Link, useLocation, useParams } from "@tanstack/react-router"
import type { ReactNode } from "react"
import { Refusal, type Business, type Person } from "../../api"
import type { components } from "../../api.gen"
import { Fact, Heading, Line, Lines, Panel, Part, Up } from "../../components/frame"
import { Bin, Pencil, Phone } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { dayName, lastContact, money, time } from "../../format"
import { oneNumber, useLive } from "../../payments"
import { isOwner, runsNumbers } from "../../roles"
import { Trouble } from "../states"
import { PhoneFacts, PhoneTrouble } from "./phone-state"

export type Details = components["schemas"]["NumberDetails"]
type At = { business: string; number: string }

/** Loads the number that the address is about, for its page and for each change to it. */
export function ForNumber({ business, children }: { business: string; children: (n: Details, at: At) => ReactNode }) {
  const { number = "" } = useParams({ strict: false })
  const found = useQuery(oneNumber(business, number))
  const at = { business, number }
  const deeper = useLocation({ select: (l) => !l.pathname.endsWith(number) })
  const gone = found.error instanceof Refusal && found.error.code === "not_found"
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        {deeper && found.data && !gone ? (
          <Link to="/b/$business/numbers/$number" params={at}>{found.data.name}</Link>
        ) : (
          <Link to="/b/$business/numbers" params={{ business }}>Numbers</Link>
        )}
      </Up>
      {gone ? (
        <Title>This number does not exist</Title>
      ) : found.data ? (
        children(found.data, at)
      ) : found.error ? (
        <>
          <Title unseen>Number</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading number" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

export function OneNumber({ person, business: { id: business } }: { person: Person; business: Business }) {
  const mayChange = runsNumbers(person)
  useLive(business)
  return (
    <ForNumber business={business}>
      {(n, at) => (
        <>
          <Heading title={n.name} />
          {n.waiting && (
            <Panel>
              <Line
                icon={<Phone />}
                title={n.heard_at ? "The new phone is not connected yet" : "Its phone is not connected yet"}
                text={n.heard_at ? "The old one works until it is." : "Payments will show once it is."}
              >
                {mayChange && (
                  <ButtonLink look="main" size="small">
                    <Link to="/b/$business/numbers/$number/phone" params={at}>Connect</Link>
                  </ButtonLink>
                )}
              </Line>
            </Panel>
          )}
          {n.phone_state && <PhoneTrouble phone={n.phone_state} />}
          <Part title="Details">
            <Panel>
              <dl>
                <Fact name="M-PESA number">{n.phone}</Fact>
                <Fact name="Last payment">
                  {n.latest ? (
                    <Link to="/b/$business/payments/$payment" params={{ business, payment: n.latest.id }} className="text-accent hover:underline">
                      {n.latest.currency} {money(n.latest.amount)}, {dayName(n.latest.time) === "Today" ? time(n.latest.time) : dayName(n.latest.time)}
                    </Link>
                  ) : (
                    "None yet"
                  )}
                </Fact>
                {n.heard_at && !n.phone_state && <Fact name="Phone’s last contact"><span className="inline-block first-letter:uppercase">{lastContact(n.heard_at)}</span></Fact>}
              </dl>
            </Panel>
            {n.heard_at && !n.phone_state && <p className="px-1 text-[13px] text-muted">This phone makes contact only when a payment arrives, so a quiet number isn’t always a problem. To see here if it’s working, update PesaCast on it, then send a test from it.</p>}
          </Part>
          {n.phone_state && <PhoneFacts phone={n.phone_state} />}
          {mayChange && <Part title="Manage">
            <Lines>
              <li>
                <Line icon={<Pencil />} title="Name and number" text={`${n.name}, ${n.phone}`}>
                  <ButtonLink size="small">
                    <Link to="/b/$business/numbers/$number/edit" params={at}>Edit</Link>
                  </ButtonLink>
                </Line>
              </li>
              {n.heard_at && (
                <li>
                  <Line icon={<Phone />} title="Phone" text="Move this number to a new phone">
                    <ButtonLink size="small">
                      <Link to="/b/$business/numbers/$number/phone" params={at}>Replace</Link>
                    </ButtonLink>
                  </Line>
                </li>
              )}
              {isOwner(person) && (
                <li>
                  <Line icon={<Bin />} title="Remove" text="Past payments stay">
                    <ButtonLink size="small" look="dangerPlain">
                      <Link to="/b/$business/numbers/$number/remove" params={at}>Remove</Link>
                    </ButtonLink>
                  </Line>
                </li>
              )}
            </Lines>
          </Part>}
        </>
      )}
    </ForNumber>
  )
}
