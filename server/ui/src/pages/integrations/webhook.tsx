import { useQuery } from "@tanstack/react-query"
import { Link, useLocation, useParams } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { ask, Refusal, type Business, type Delivery, type Webhook } from "../../api"
import { Act } from "../../components/act"
import { Fact, Heading, Line, Lines, Panel, Part, Said, Up, Warn } from "../../components/frame"
import { Bin, Check, KeyIcon, Pause, Pencil, Send, Warning } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { Segments } from "../../components/ui/segments"
import { count, lastContact, signed, who } from "../../format"
import { changed, deliveries, numbers, oneWebhook, useLive, whileSending } from "../../payments"
import { Trouble } from "../states"
import { state, whatWentWrong } from "./words"

type At = { business: string; webhook: string }

/** Loads the webhook that the address is about, for its page and for each change to it. */
export function ForWebhook({ business, children }: { business: string; children: (w: Webhook, at: At) => ReactNode }) {
  const { webhook = "" } = useParams({ strict: false })
  const found = useQuery(oneWebhook(business, webhook))
  const at = { business, webhook }
  const deeper = useLocation({ select: (l) => !l.pathname.endsWith(webhook) })
  const gone = found.error instanceof Refusal && found.error.code === "not_found"
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        {deeper && found.data && !gone ? (
          <Link to="/b/$business/integrations/webhooks/$webhook" params={at}>{found.data.name}</Link>
        ) : (
          <Link to="/b/$business/integrations" params={{ business }}>Integrations</Link>
        )}
      </Up>
      {gone ? (
        <Title>This webhook does not exist</Title>
      ) : found.data ? (
        children(found.data, at)
      ) : found.error ? (
        <>
          <Title unseen>Webhook</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading webhook" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

/** Sends a test, and starts the webhook if its system accepts that. */
export function Start({ at, again, started }: { at: At; again?: boolean; started?: () => void }) {
  const [no, setNo] = useState("")
  return (
    <>
      {no && (
        <div role="alert">
          <Warn>The test failed. {no}</Warn>
        </div>
      )}
      <div className="flex flex-wrap gap-2.5 *:w-auto">
        <Act
          act={async () => {
            setNo("")
            const got = await ask("post", "/api/businesses/{business}/webhooks/{webhook}/start", undefined, { in: at })
            if (!got.started) return setNo(whatWentWrong(got))
            await changed(at.business)
            started?.()
          }}
        >
          {again ? "Send a test and start again" : "Send a test and start"}
        </Act>
      </div>
    </>
  )
}

export function OneWebhook({ business: { id: business } }: { business: Business }) {
  useLive(business)
  return <ForWebhook business={business}>{(w, at) => <Details webhook={w} at={at} />}</ForWebhook>
}

function Details({ webhook: w, at }: { webhook: Webhook; at: At }) {
  const now = state(w)
  const all = useQuery(numbers(at.business))
  const names = all.data?.filter((n) => w.numbers.includes(n.id)).map((n) => n.name).join(", ")
  return (
    <>
      {!now.bad && <Said />}
      <Heading title={w.name} />
      <div role="status">
        <Panel>
          <Line icon={now.bad ? <Warning /> : w.paused ? <Pause /> : <Check />} warn={now.bad} title={now.title} text={now.text} />
        </Panel>
      </div>
      {w.paused && w.has_secret && <Start at={at} again={w.paused !== "new"} />}
      {!w.has_secret && <Warn>Its signing secret was lost with the server’s key file. Replace the secret below, then start it again.</Warn>}
      <Part title="Details">
        <Panel>
          <dl>
            <Fact name="Address">{w.url}</Fact>
            <Fact name="Numbers">{w.every_number ? "Every number" : names || "None"}</Fact>
            <Fact name="Gets">
              {w.money_out ? "Money in and out" : "Money in"}
              {w.balances && ", with balances"}
            </Fact>
          </dl>
        </Panel>
      </Part>
      <Sent webhook={w} at={at} />
      <Part title="Manage">
        <Lines>
          <li>
            <Line icon={<Pencil />} title="Address and what it gets">
              <ButtonLink size="small">
                <Link to="/b/$business/integrations/webhooks/$webhook/edit" params={at}>Edit</Link>
              </ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<KeyIcon />} title="Signing secret" text="If it is lost, or someone else saw it">
              <ButtonLink size="small">
                <Link to="/b/$business/integrations/webhooks/$webhook/secret" params={at}>Replace</Link>
              </ButtonLink>
            </Line>
          </li>
          {!w.paused && (
            <li>
              <Line icon={<Pause />} title="Pause" text="Payments are kept for it">
                <Act look="plain" size="small" act={async () => {
                  await ask("post", "/api/businesses/{business}/webhooks/{webhook}/pause", undefined, { in: at })
                  await changed(at.business)
                }}>
                  Pause
                </Act>
              </Line>
            </li>
          )}
          <li>
            <Line icon={<Bin />} title="Remove" text="Payments stay in PesaCast">
              <ButtonLink size="small" look="dangerPlain">
                <Link to="/b/$business/integrations/webhooks/$webhook/remove" params={at}>Remove</Link>
              </ButtonLink>
            </Line>
          </li>
        </Lines>
      </Part>
    </>
  )
}

const shows = [["all", "All"], ["failed", "Refused"]] as const

function Sent({ webhook: w, at }: { webhook: Webhook; at: At }) {
  const [show, setShow] = useState<"all" | "failed">("all")
  const only = w.failed > 0 ? show : "all"
  const sent = useQuery({
    ...deliveries(at.business, at.webhook, only === "failed" ? "failed" : undefined),
    refetchInterval: (q) => whileSending(w, q.state.data?.some((d) => d.state === "waiting")),
  })
  return (
    <Part title="Payments sent" action={w.failed > 0 && <Segments label="Show" items={shows} value={only} onPick={setShow} />}>
      {w.failed > 0 && (
        <>
          <Warn>
            {count(w.failed, "payment")} {w.failed === 1 ? "was" : "were"} refused and will not be sent again by itself. Have your software fixed, then send {w.failed === 1 ? "it" : "them"} again.
          </Warn>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act look="raised" act={async () => {
              await ask("post", "/api/businesses/{business}/webhooks/{webhook}/send-again", {}, { in: at })
              await changed(at.business)
            }}>
              Send refused payments again
            </Act>
          </div>
        </>
      )}
      {sent.data ? (
        sent.data.length > 0 ? (
          <Lines label="Payments sent">
            {sent.data.map((d) => (
              <li key={d.payment.id}>
                <OneDelivery delivery={d} at={at} />
              </li>
            ))}
          </Lines>
        ) : (
          <Panel>
            <Line icon={<Send />} title="None yet" text="Payments that arrive from now on are listed here" />
          </Panel>
        )
      ) : sent.error ? (
        <Trouble error={sent.error} again={() => void sent.refetch()} />
      ) : (
        <div role="status" aria-label="Loading payments sent" className="wait bone h-24 rounded-2xl" />
      )}
      {sent.data && sent.data.length >= 50 && <p className="px-1 text-[13px] text-muted">The newest 50.</p>}
    </Part>
  )
}

function OneDelivery({ delivery: d, at }: { delivery: Delivery; at: At }) {
  const how =
    d.state === "delivered" ? `Sent ${lastContact(d.tried_at ?? d.payment.time)}` : d.state === "failed" ? whatWentWrong(d) : d.tries > 0 ? `Waiting. ${whatWentWrong(d)}` : "Waiting"
  return (
    <div className="flex min-h-[68px] items-center gap-3.5 py-3 pr-4 pl-5">
      <div className="min-w-0 flex-1">
        <p className="font-medium wrap-anywhere">
          <Link to="/b/$business/payments/$payment" params={{ business: at.business, payment: d.payment.id }} className="hover:underline">
            {signed(d.payment)} · {who(d.payment)}
          </Link>
        </p>
        <p className={`text-[13px] wrap-anywhere ${d.state === "failed" ? "text-bad" : "text-muted"}`}>{how}</p>
      </div>
      {d.state !== "waiting" && (
        <Act look="plain" size="small" act={async () => {
          await ask("post", "/api/businesses/{business}/webhooks/{webhook}/send-again", { payment: d.payment.id }, { in: at })
          await changed(at.business)
        }}>
          Send again<span className="sr-only"> {d.payment.ref}</span>
        </Act>
      )}
    </div>
  )
}
