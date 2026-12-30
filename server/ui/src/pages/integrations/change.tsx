import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { ask, type Business, type Webhook } from "../../api"
import { Act } from "../../components/act"
import { Form } from "../../components/form"
import { Heading, Line, Lines, Panel, Up, Warn } from "../../components/frame"
import { Check, Stop, Warning } from "../../components/icons"
import { Once } from "../../components/once"
import { ButtonLink } from "../../components/ui/button"
import { count } from "../../format"
import { changed } from "../../payments"
import { current } from "../settings"
import { AccessFields, useAccess } from "./access"
import { ForWebhook, Start } from "./webhook"
import { guide } from "./words"

const fields = (now?: Webhook) => [
  { name: "name" as const, label: "Name", hint: "What gets the payments, like “Online shop”", defaultValue: now?.name, maxLength: 80, autoComplete: "off", missing: "Enter a name." },
  { name: "url" as const, label: "Address", inputMode: "url" as const, autoCapitalize: "none", spellCheck: false, hint: "Where your software takes payments, like https://shop.example.com/payments", defaultValue: now?.url, autoComplete: "off", missing: "Enter the address." },
  current,
]

/** The secret goes into the other system first. Only then can a test arrive. */
function Secret({ at, secret, replaced }: { at: { business: string; webhook: string }; secret: string; replaced?: boolean }) {
  const go = useNavigate()
  return (
    <>
      <Heading title="Copy the signing secret" text="It is shown only now." />
      <Once values={[["Signing secret", secret]]} />
      <p className="px-1 text-muted">
        Put it in your software, which checks with it that payments really come from here.{" "}
        <a href={guide} target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
          How to check it
        </a>
      </p>
      <p className="px-1 text-muted">{replaced ? "The webhook is paused until you start it again." : "Then start the webhook."} Payments that arrive before that are kept for it.</p>
      <Start at={at} again={replaced} started={() => void go({ to: "/b/$business/integrations/webhooks/$webhook", params: at, state: { said: "The test arrived. Payments are now sent as they come in." }, replace: true })} />
      <p className="px-1">
        <Link to="/b/$business/integrations/webhooks/$webhook" params={at} replace className="inline-flex min-h-11 items-center font-medium text-muted hover:text-ink">
          Start it later
        </Link>
      </p>
    </>
  )
}

export function AddWebhook({ business: { id: business } }: { business: Business }) {
  const [access, setAccess] = useAccess()
  const [made, setMade] = useState<{ id: string; secret: string }>()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/b/$business/integrations" params={{ business }}>Integrations</Link>
      </Up>
      {made ? (
        <Secret at={{ business, webhook: made.id }} secret={made.secret} />
      ) : (
        <>
          <Heading title="Add a webhook" text="Each payment is sent to your software as it arrives." />
          <Panel>
            <div className="p-5">
              <Form
                fields={fields()}
                extra={(problem, edited) => <AccessFields business={business} value={access} set={(v) => (edited(), setAccess(v))} problem={problem("numbers")} />}
                button="Continue"
                cancel={<Link to="/b/$business/integrations" params={{ business }}>Cancel</Link>}
                send={async (form) => {
                  const got = await ask("post", "/api/businesses/{business}/webhooks", { ...form, ...access }, { in: { business } })
                  await changed(business)
                  setMade(got)
                }}
              />
            </div>
          </Panel>
        </>
      )}
    </main>
  )
}

export function EditWebhook({ business }: { business: Business }) {
  return <ForWebhook business={business.id}>{(w, at) => <Edit key={w.id} webhook={w} at={at} />}</ForWebhook>
}

function Edit({ webhook: w, at }: { webhook: Webhook; at: { business: string; webhook: string } }) {
  const [access, setAccess] = useAccess(w)
  const go = useNavigate()
  const kept = w.waiting + w.failed
  const less = (!!access.account && access.account !== w.account) || (w.money_out && !access.money_out) || (!access.every_number && (w.every_number || w.numbers.some((id) => !access.numbers.includes(id))))
  return (
    <>
      <Heading title={`Edit ${w.name}`} text="If you change the address, start it again with a test." />
      <Panel>
        <div className="p-5">
          <Form
            fields={fields(w)}
            extra={(problem, edited) => (
              <>
                <AccessFields business={at.business} value={access} set={(v) => (edited(), setAccess(v))} problem={problem("numbers")} />
                {less && kept > 0 && <Warn>{count(kept, "payment")} {kept === 1 ? "has" : "have"} not been taken yet. Those it no longer gets will not be sent to it, also if you change this back.</Warn>}
              </>
            )}
            button="Save"
            cancel={<Link to="/b/$business/integrations/webhooks/$webhook" params={at}>Cancel</Link>}
            send={async (form) => {
              await ask("patch", "/api/businesses/{business}/webhooks/{webhook}", { ...form, ...access }, { in: at })
              await changed(at.business)
              await go({ to: "/b/$business/integrations/webhooks/$webhook", params: at, state: { said: "Saved." }, replace: true })
            }}
          />
        </div>
      </Panel>
    </>
  )
}

export function ReplaceSecret({ business }: { business: Business }) {
  const [secret, setSecret] = useState("")
  return (
    <ForWebhook business={business.id}>
      {(_, at) =>
        secret ? (
          <Secret at={at} secret={secret} replaced />
        ) : (
          <>
            <Heading title="Replace the signing secret?" />
            <Warn>The webhook pauses until your software has the new secret and a test arrives. Payments are kept for it.</Warn>
            <Panel>
              <div className="p-5">
                <Form
                  fields={[current]}
                  button="Replace secret"
                  cancel={<Link to="/b/$business/integrations/webhooks/$webhook" params={at}>Cancel</Link>}
                  send={async (form) => {
                    const got = await ask("post", "/api/businesses/{business}/webhooks/{webhook}/secret", form, { in: at })
                    await changed(at.business)
                    setSecret(got.secret)
                  }}
                />
              </div>
            </Panel>
          </>
        )
      }
    </ForWebhook>
  )
}

export function RemoveWebhook({ business }: { business: Business }) {
  const go = useNavigate()
  return (
    <ForWebhook business={business.id}>
      {(w, at) => (
        <>
          <Heading title={`Remove ${w.name}?`} />
          <Lines>
            <li><Line icon={<Stop />} title="It gets no more payments" text="This can’t be undone. You can add it again, with a new secret." /></li>
            {w.waiting > 0 && <li><Line icon={<Warning />} warn title={`${count(w.waiting, "payment")} will not be sent to it`} text="They are still waiting. Start it first if it needs them." /></li>}
            <li><Line icon={<Check />} title="Payments stay in PesaCast" /></li>
          </Lines>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act
              look="danger"
              act={async () => {
                await ask("delete", "/api/businesses/{business}/webhooks/{webhook}", undefined, { in: at })
                await go({ to: "/b/$business/integrations", params: { business: business.id }, state: { said: `${w.name} was removed.` }, replace: true })
                await changed(business.id)
              }}
            >
              Remove webhook
            </Act>
            <ButtonLink look="raised">
              <Link to="/b/$business/integrations/webhooks/$webhook" params={at}>Cancel</Link>
            </ButtonLink>
          </div>
        </>
      )}
    </ForWebhook>
  )
}
