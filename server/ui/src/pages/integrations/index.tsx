import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { Business, Key, Webhook } from "../../api"
import { Heading, Line, Lines, Panel, Part, Said } from "../../components/frame"
import { KeyIcon, Next, Plus, Send } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { lastContact } from "../../format"
import { integrations, useLive } from "../../payments"
import { Trouble } from "../states"
import { guide, sees, state } from "./words"

export function Integrations({ business: { id: business } }: { business: Business }) {
  useLive(business)
  const all = useQuery(integrations(business))
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Said />
      <Heading
        title="Integrations"
        text={
          <>
            Connect your shop’s website or other software.{" "}
            <a href={guide} target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
              Guide for developers
            </a>
          </>
        }
      />
      {all.data ? (
        <>
          <Webhooks business={business} all={all.data.webhooks} />
          <Keys business={business} all={all.data.keys} />
        </>
      ) : all.error ? (
        <Trouble error={all.error} again={() => void all.refetch()} />
      ) : (
        <div role="status" aria-label="Loading integrations" className="wait bone h-52 rounded-2xl" />
      )}
    </main>
  )
}

function Webhooks({ business, all }: { business: string; all: Webhook[] }) {
  return (
    <Part
      title="Webhooks"
      action={
        <ButtonLink look="raised" size="small">
          <Link to="/b/$business/integrations/webhooks/new" params={{ business }}>
            <Plus />
            Add webhook
          </Link>
        </ButtonLink>
      }
    >
      {all.length > 0 ? (
        <Lines label="Webhooks">
          {all.map((w) => {
            const now = state(w)
            return (
              <li key={w.id}>
                <Link to="/b/$business/integrations/webhooks/$webhook" params={{ business, webhook: w.id }} className="block -outline-offset-3 hover:bg-fill/50">
                  <Line icon={<Send />} warn={now.bad} title={w.name} text={new URL(w.url).host}>
                    <span className="flex flex-none items-center gap-3">
                      <span className={`rounded-md px-2 py-0.5 text-[13px] font-medium ${now.bad ? "bg-warn-tint text-warn" : now.short === "Working" ? "bg-tint text-green" : "bg-fill text-muted"}`}>{now.short}</span>
                      <span className="text-muted max-sm:hidden">
                        <Next />
                      </span>
                    </span>
                  </Line>
                </Link>
              </li>
            )
          })}
        </Lines>
      ) : (
        <Panel>
          <Line icon={<Send />} title="No webhooks yet" text="Each payment is sent to your software as it arrives" />
        </Panel>
      )}
    </Part>
  )
}

function Keys({ business, all }: { business: string; all: Key[] }) {
  return (
    <Part
      title="API keys"
      action={
        <ButtonLink look="raised" size="small">
          <Link to="/b/$business/integrations/keys/new" params={{ business }}>
            <Plus />
            Add key
          </Link>
        </ButtonLink>
      }
    >
      {all.length > 0 ? (
        <Lines label="API keys">
          {all.map((k) => (
            <li key={k.id}>
              <Line
                icon={<KeyIcon />}
                title={k.name}
                text={
                  <>
                    <span className="block">{sees(k)}</span>
                    Ends in <span className="font-mono">{k.end}</span>. {k.used_at ? `Used ${lastContact(k.used_at)}` : "Not used yet"}
                  </>
                }
              >
                <ButtonLink size="small" look="dangerPlain">
                  <Link to="/b/$business/integrations/keys/$key/remove" params={{ business, key: k.id }}>
                    Remove<span className="sr-only"> {k.name}</span>
                  </Link>
                </ButtonLink>
              </Line>
            </li>
          ))}
        </Lines>
      ) : (
        <Panel>
          <Line icon={<KeyIcon />} title="No API keys yet" text="Your software can look up payments with one" />
        </Panel>
      )}
    </Part>
  )
}
