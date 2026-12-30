import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState } from "react"
import { ask, type Business } from "../../api"
import { Act } from "../../components/act"
import { Form } from "../../components/form"
import { Heading, Line, Lines, Panel, Part, Up, Warn } from "../../components/frame"
import { Stop } from "../../components/icons"
import { Once } from "../../components/once"
import { Command, Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { changed, integrations } from "../../payments"
import { current } from "../settings"
import { Trouble } from "../states"
import { AccessFields, useAccess } from "./access"
import { guide } from "./words"

const Back = ({ business }: { business: string }) => (
  <Up>
    <Link to="/b/$business/integrations" params={{ business }}>Integrations</Link>
  </Up>
)

export function AddKey({ business: { id: business } }: { business: Business }) {
  const [access, setAccess] = useAccess()
  const [token, setToken] = useState("")
  const known = useQuery(integrations(business))
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Back business={business} />
      {token ? (
        <>
          <Heading title="Copy your key" text="It is shown only now." />
          <Once values={[["API key", token]]} />
          <Warn>Keep it on your server, never in a web page or an app. Anyone who has it can read these payments.</Warn>
          <Part title="Try it">
            <Command>{`curl -H "Authorization: Bearer ${token}" ${known.data?.address || window.location.origin}/v1/payments`}</Command>
            <p className="px-1 text-[13px] text-muted">
              The{" "}
              <a href={guide} target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
                guide for developers
              </a>{" "}
              shows what else you can ask.
            </p>
          </Part>
          <div className="flex *:w-auto">
            <ButtonLink look="main">
              <Link to="/b/$business/integrations" params={{ business }}>I’ve saved it</Link>
            </ButtonLink>
          </div>
        </>
      ) : (
        <>
          <Heading title="Add an API key" text="Your software uses it to look up payments. It can’t change anything." />
          <Panel>
            <div className="p-5">
              <Form
                fields={[{ name: "name", label: "Name", hint: "What will use it, like “Online shop”", maxLength: 80, autoComplete: "off", missing: "Enter a name." }, current]}
                extra={(problem, edited) => <AccessFields business={business} value={access} set={(v) => (edited(), setAccess(v))} problem={problem("numbers")} />}
                button="Make key"
                cancel={<Link to="/b/$business/integrations" params={{ business }}>Cancel</Link>}
                send={async (form) => {
                  const made = await ask("post", "/api/businesses/{business}/keys", { ...form, ...access }, { in: { business } })
                  await changed(business)
                  setToken(made.token)
                }}
              />
            </div>
          </Panel>
        </>
      )}
    </main>
  )
}

export function RemoveKey({ business: { id: business } }: { business: Business }) {
  const { key = "" } = useParams({ strict: false })
  const all = useQuery(integrations(business))
  const go = useNavigate()
  const k = all.data?.keys.find((one) => one.id === key)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Back business={business} />
      {k ? (
        <>
          <Heading title={`Remove ${k.name}?`} />
          <Lines>
            <li><Line icon={<Stop />} title="Software that uses this key stops working right away" text="This can’t be undone. You can make a new key at any time." /></li>
          </Lines>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act
              look="danger"
              act={async () => {
                await ask("delete", "/api/businesses/{business}/keys/{key}", undefined, { in: { business, key } })
                await go({ to: "/b/$business/integrations", params: { business }, state: { said: `${k.name} was removed.` }, replace: true })
                await changed(business)
              }}
            >
              Remove key
            </Act>
            <ButtonLink look="raised">
              <Link to="/b/$business/integrations" params={{ business }}>Cancel</Link>
            </ButtonLink>
          </div>
        </>
      ) : all.data ? (
        <Title>This key does not exist</Title>
      ) : all.error ? (
        <Trouble error={all.error} again={() => void all.refetch()} />
      ) : null}
    </main>
  )
}
