import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { ask, type Business, type Connection } from "../../api"
import { Act } from "../../components/act"
import { Form } from "../../components/form"
import { Heading, Line, Lines, Panel, Up } from "../../components/frame"
import { Check, Phone, Stop, Warning } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { changed } from "../../payments"
import { Connect, GetApp, onThePhone } from "./connect"
import { ForNumber, type Details } from "./one"

const fields = (now?: Details) => [
  { name: "name" as const, label: "Name", hint: "For example, a branch or a till", defaultValue: now?.name, maxLength: 80, autoComplete: "off", missing: "Enter a name." },
  { name: "phone" as const, label: "M-PESA number or till", inputMode: "tel" as const, defaultValue: now?.phone, maxLength: 30, autoComplete: "off", missing: "Enter the phone or till number." },
]

export function AddNumber({ business: { id: business } }: { business: Business }) {
  const [made, setMade] = useState<{ name: string; to: Connection }>()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/b/$business/numbers" params={{ business }}>
          Numbers
        </Link>
      </Up>
      {made ? (
        <Connect business={business} {...made} />
      ) : (
        <>
          <Heading title="Add a number" text="You’ll need the phone that gets its M-PESA messages." />
          <Panel>
            <div className="p-5">
              <Form
                fields={fields()}
                button="Continue"
                cancel={<Link to="/b/$business/numbers" params={{ business }}>Cancel</Link>}
                send={async (form) => {
                  const to = await ask("post", "/api/businesses/{business}/numbers", form, { in: { business } })
                  await changed(business)
                  setMade({ name: form.name, to })
                }}
              />
            </div>
          </Panel>
          <p className="px-1 text-[13px] text-muted">{onThePhone}</p>
          <GetApp />
        </>
      )}
    </main>
  )
}

export function EditNumber({ business }: { business: Business }) {
  const go = useNavigate()
  return (
    <ForNumber business={business.id}>
      {(n, at) => (
        <>
          <Heading title={`Edit ${n.name}`} />
          <Panel>
            <div className="p-5">
              <Form
                fields={fields(n)}
                button="Save"
                cancel={<Link to="/b/$business/numbers/$number" params={at}>Cancel</Link>}
                send={async (form) => {
                  await ask("patch", "/api/businesses/{business}/numbers/{number}", form, { in: at })
                  await changed(business.id)
                  await go({ to: "/b/$business/numbers/$number", params: at, replace: true })
                }}
              />
            </div>
          </Panel>
        </>
      )}
    </ForNumber>
  )
}

/** Connects the first phone of a number, or a new one in place of the old. */
export function ConnectPhone({ business }: { business: Business }) {
  const [to, setTo] = useState<Connection>()
  return (
    <ForNumber business={business.id}>
      {(n, at) =>
        to ? (
          <Connect business={business.id} name={n.name} to={to} />
        ) : (
          <>
            <Heading title={n.heard_at ? "Replace the phone?" : `Connect the phone for ${n.name}`} text={n.heard_at ? `For ${n.name}.` : undefined} />
            <Lines>
              {n.heard_at && (
                <>
                  <li><Line icon={<Check />} title="The old phone works until the new one connects" text="Then it stops. Past payments stay." /></li>
                  <li><Line icon={<Warning />} warn title="Unsent payments on the old phone are lost" text="If you can, let it send them first." /></li>
                </>
              )}
              <li><Line icon={<Phone />} title="Have the phone that gets the M-PESA messages ready" text={onThePhone} /></li>
            </Lines>
            <GetApp />
            <div className="flex flex-wrap gap-2.5 *:w-auto">
              <Act act={async () => setTo(await ask("post", "/api/businesses/{business}/numbers/{number}/replace", undefined, { in: at }))}>{n.heard_at ? "Connect new phone" : "Continue"}</Act>
              <ButtonLink look="raised">
                <Link to="/b/$business/numbers/$number" params={at}>Cancel</Link>
              </ButtonLink>
            </div>
          </>
        )
      }
    </ForNumber>
  )
}

export function RemoveNumber({ business }: { business: Business }) {
  const go = useNavigate()
  return (
    <ForNumber business={business.id}>
      {(n, at) => (
        <>
          <Heading title={`Remove ${n.name}?`} />
          <Lines>
            <li><Line icon={<Stop />} title="New payments stop right away" text="This can’t be undone. To use it again, add it as a new number." /></li>
            <li><Line icon={<Check />} title="Past payments stay in your totals" /></li>
            <li><Line icon={<Warning />} warn title="Unsent payments are lost" text="If the phone still has some, let it send them first." /></li>
          </Lines>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act
              look="danger"
              act={async () => {
                await ask("delete", "/api/businesses/{business}/numbers/{number}", undefined, { in: at })
                await go({ to: "/b/$business/numbers", params: { business: business.id }, state: { said: `${n.name} was removed.` }, replace: true })
                await changed(business.id)
              }}
            >
              Remove number
            </Act>
            <ButtonLink look="raised">
              <Link to="/b/$business/numbers/$number" params={at}>Cancel</Link>
            </ButtonLink>
          </div>
        </>
      )}
    </ForNumber>
  )
}
