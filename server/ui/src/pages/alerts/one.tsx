import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { ask, type Alert, type AlertResult, type Alerts as All, type Business, type Recipient, type Tried } from "../../api"
import { Act } from "../../components/act"
import { Fact, Heading, Line, Lines, Panel, Part, Said, Up, Warn } from "../../components/frame"
import { Bin, Check, Mail, Message, Next, Pause, Pencil, Send, Warning } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { Segments } from "../../components/ui/segments"
import { cameIn, dayName, lastContact, signed, time, who } from "../../format"
import { alertResults, changed, numbers, useLive } from "../../payments"
import { Trouble } from "../states"
import { ForAlerts, Stopped, ToAlerts } from "."
import { conditions, inSettings, only, people, tells, together, why } from "./words"

type At = { business: string; alert: string }

/** The alert that the address is about. `bare` leaves the way up to the page. */
export function ForAlert({ business, deeper, bare, children }: { business: string; deeper?: boolean; bare?: boolean; children: (a: Alert, all: All, at: At) => ReactNode }) {
  const { alert = "" } = useParams({ strict: false })
  const at = { business, alert }
  return (
    <ForAlerts business={business} name="Alert" up={!deeper && <ToAlerts business={business} />}>
      {(all) => {
        const a = all.alerts.find((x) => x.id === alert)
        if (!a) return <><ToAlerts business={business} /><Title>This alert does not exist</Title></>
        return (
          <>
            {deeper && !bare && <Up><Link to="/b/$business/alerts/$alert" params={at}>{a.name}</Link></Up>}
            {children(a, all, at)}
          </>
        )
      }}
    </ForAlerts>
  )
}

/** Sends a text of an alert to someone who is there already, with a payment that is made up. */
export const sendTest = (business: string, to: Recipient, name: string, text: string) =>
  ask("post", "/api/businesses/{business}/recipients/{recipient}/test", { name, text }, { in: { business, recipient: to.id } })

/** What a test that did not work says. */
export const NoTest = ({ kind, tried }: { kind: Recipient["kind"]; tried: Tried }) => (
  <Warn>
    The test {tried.problem === "no_receipt" ? "may not have been sent" : "was not sent"}. {tried.problem === "no_receipt" ? "Your provider did not answer. Ask if it arrived." : why(kind, tried.problem)}
  </Warn>
)

export function OneAlert({ business: { id: business } }: { business: Business }) {
  useLive(business)
  return <ForAlert business={business}>{(a, all, at) => <Details key={a.id} alert={a} all={all} at={at} />}</ForAlert>
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

function Details({ alert: a, all, at }: { alert: Alert; all: All; at: At }) {
  const own = useQuery(numbers(at.business))
  const to = people(a, all.recipients)
  const nobody = a.actions.length === 0
  const only_if = conditions(only(a), own.data)
  const off = nobody
    ? "Nobody is left to send to. Edit it and choose someone."
    : a.paused === "restored"
      ? "A backup was put back. Turn it on only if no other server sends the same alerts."
      : "Payments that arrive while it is off send nothing, also later"
  const edit = <Link to="/b/$business/alerts/$alert/edit" params={at}><Pencil />Edit</Link>
  return (
    <>
      <Said />
      <Heading title={a.name} />
      {!a.paused && <Stopped all={all} of={to.map((r) => r.kind)} />}
      <Panel>
        <div role="status">
          <Line icon={a.paused ? <Pause /> : <Check />} warn={nobody || a.paused === "restored"} wide={!!a.paused} title={a.paused ? "Off" : "On"} text={a.paused ? off : a.last ? `Last payment ${lastContact(a.last.at)}` : "Nothing sent yet"}>
            {!nobody && (
              <Act look="plain" size="small" act={async () => {
                await ask("post", `/api/businesses/{business}/alerts/{alert}/${a.paused ? "start" : "pause"}`, undefined, { in: at })
                await changed(at.business)
              }}>
                {a.paused ? "Turn on" : "Turn off"}
              </Act>
            )}
          </Line>
        </div>
      </Panel>
      <Tests alert={a} to={to} business={at.business} />
      <Part title="What it does" action={<ButtonLink look="raised" size="small">{edit}</ButtonLink>}>
        <Panel>
          <dl>
            <Fact name="When">{a.direction === "in" ? "Money comes in" : "Money goes out"}</Fact>
            {only_if && <Fact name="Only if">{only_if}</Fact>}
            <Fact name="Then">{to.length ? capital(tells(to).join(", ")) : "Nobody gets a message"}</Fact>
            {to.some((r) => r.kind === "sms") && <Fact name="Limit">{a.sms_limit.toLocaleString("en-US")} SMS a day</Fact>}
          </dl>
        </Panel>
        <p className="px-1 text-[13px] text-muted">If a payment reaches your server more than an hour late, nothing is sent.</p>
      </Part>
      <Results at={at} />
      <Panel>
        <Line icon={<Bin />} title="Remove this alert" text="Payments stay in PesaCast">
          <ButtonLink size="small" look="dangerPlain">
            <Link to="/b/$business/alerts/$alert/remove" params={at}>Remove<span className="sr-only"> this alert</span></Link>
          </ButtonLink>
        </Line>
      </Panel>
    </>
  )
}

/** For those who never got a message. It stays after a test, to say what to look at. */
function Tests({ alert: a, to, business }: { alert: Alert; to: Recipient[]; business: string }) {
  const [tried, setTried] = useState<Record<string, Tried>>({})
  const shown = to.filter((r) => !r.tested_at || tried[r.id])
  if (shown.length === 0) return null
  return (
    <div className="grid gap-2.5">
      {shown.map((r) => {
        const got = tried[r.id], what = r.kind === "sms" ? "SMS" : "email"
        return (
          <div key={r.id} className="grid gap-2.5">
            {got && !got.ok && <div role="alert"><NoTest kind={r.kind} tried={got} /></div>}
            <Panel>
              <div role="status">
                {got?.ok ? (
                  <Line icon={<Check />} title={`Test sent to ${r.name}`} text={`Ask ${r.name} if it arrived. If not, check your ${what} settings.`} />
                ) : (
                  <Line icon={r.kind === "sms" ? <Message /> : <Mail />} wide title="Not tested yet" text={`See that the ${what} really reaches ${r.name}`}>
                    <Act look="plain" size="small" act={async () => {
                      const result = await sendTest(business, r, a.name, a.actions.find((x) => x.recipient === r.id)?.text ?? "")
                      setTried((all) => ({ ...all, [r.id]: result }))
                      await changed(business)
                    }}>
                      Send a test<span className="sr-only"> to {r.name}</span>
                    </Act>
                  </Line>
                )}
              </div>
            </Panel>
          </div>
        )
      })}
    </div>
  )
}

const shows = [["all", "All"], ["problems", "Problems"]] as const

function Results({ at }: { at: At }) {
  const [show, setShow] = useState<"all" | "problems">("all")
  const found = useQuery(alertResults(at.business, at.alert, show === "problems" ? "problems" : undefined))
  const none = show === "all" && found.data?.length === 0
  return (
    <Part title="Payments that fit" action={!none && found.data && <Segments label="Show" items={shows} value={show} onPick={setShow} />}>
      {found.data ? (
        found.data.length > 0 ? (
          <Lines label="Payments that fit">
            {found.data.map((r) => (
              <li key={r.payment.id}>
                <OneResult result={r} at={at} />
              </li>
            ))}
          </Lines>
        ) : (
          <Panel>
            {none ? <Line icon={<Send />} title="None yet" text="Each message is listed here, also if it could not be sent" /> : <Line icon={<Check />} title="No problems" text="In the last 30 days" />}
          </Panel>
        )
      ) : found.error ? (
        <Trouble error={found.error} again={() => void found.refetch()} />
      ) : (
        <div role="status" aria-label="Loading payments that fit" className="wait bone h-24 rounded-2xl" />
      )}
      {!!found.data?.length && <p className="px-1 text-[13px] text-muted">{found.data.length >= 50 && "The newest 50. "}Kept for 30 days. “Sent” means that your provider took it, not that it arrived.</p>}
    </Part>
  )
}

type Sent = AlertResult["messages"][number]

function OneResult({ result: { payment: p, messages }, at }: { result: AlertResult; at: At }) {
  const late = messages.length > 0 && messages.every((m) => m.problem === "late")
  return (
    <div className="grid gap-2 px-4 py-3.5">
      <Link to="/b/$business/payments/$payment" params={{ business: at.business, payment: p.id }} className="flex min-h-11 items-start justify-between gap-4 rounded-md">
        <span className="min-w-0 flex-1">
          <span className="block font-medium wrap-anywhere">{who(p)}</span>
          <span className="block text-[13px] text-muted">{dayName(p.time)}, {time(p.time)}</span>
        </span>
        <span className={`flex flex-none items-center gap-1.5 font-semibold tabular-nums ${cameIn(p) ? "text-green" : ""}`}>
          {signed(p)}
          <span className="text-muted"><Next /></span>
        </span>
      </Link>
      {late ? (
        <Became bad title="Nothing sent" text={why("sms", "late")}>
          <Link to="/b/$business/numbers/$number" params={{ business: at.business, number: p.number.id }} className={link}>See if the phone was offline</Link>
        </Became>
      ) : (
        messages.map((m, i) => <OneMessage key={i} message={m} />)
      )}
    </div>
  )
}

const link = "inline-flex min-h-11 items-center font-medium text-accent underline underline-offset-2"

function OneMessage({ message: m }: { message: Sent }) {
  const what = `${m.kind === "sms" ? "SMS" : "Email"} to ${m.name}`
  if (m.state === "sent") return <Became title={`${what} sent`} />
  if (m.state === "waiting" || m.state === "sending") return <Became waiting title={`${what} is on its way`} text={m.problem && `${why(m.kind, m.problem)} Trying again.`} />
  return (
    <Became bad title={m.state === "unsure" ? `${what} may have been sent` : `${what} not sent`} text={why(m.kind, m.problem)}>
      {inSettings(m.problem) && <Link to={m.kind === "sms" ? "/settings/sms" : "/settings/email"} className={link}>Check {m.kind === "sms" ? "SMS" : "email"} settings</Link>}
    </Became>
  )
}

function Became({ bad, waiting, title, text, children }: { bad?: boolean; waiting?: boolean; title: string; text?: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex gap-2 text-sm">
      <span className={`pt-0.5 [&>svg]:size-4 ${bad ? "text-warn" : waiting ? "text-muted" : "text-green"}`}>{bad ? <Warning /> : waiting ? <Send /> : <Check />}</span>
      <div className="min-w-0 flex-1">
        <p className={`wrap-anywhere ${bad ? "font-medium text-warn" : ""}`}>{title}</p>
        {text && <p className="text-muted">{text}</p>}
        {children}
      </div>
    </div>
  )
}

export function RemoveAlert({ business }: { business: Business }) {
  const go = useNavigate()
  return (
    <ForAlert business={business.id} deeper>
      {(a, all, at) => {
        const names = [...new Set(people(a, all.recipients).map((r) => r.name))]
        return (
          <>
            <Heading title={`Remove ${a.name}?`} />
            <div className="grid gap-2.5 px-1 text-muted">
              <p>{names.length > 0 && `${together(names)} ${names.length > 1 ? "get" : "gets"} no more messages from it. `}Its list of sent messages is deleted too. Your payments stay.</p>
              {!a.paused && <p>To stop it for a while, turn it off instead.</p>}
            </div>
            <div className="flex flex-wrap gap-2.5 *:w-auto">
              <Act
                look="danger"
                act={async () => {
                  await ask("delete", "/api/businesses/{business}/alerts/{alert}", undefined, { in: at })
                  await go({ to: "/b/$business/alerts", params: { business: business.id }, state: { said: `${a.name} was removed.` }, replace: true })
                  await changed(business.id)
                }}
              >
                Remove alert
              </Act>
              <ButtonLink look="raised"><Link to="/b/$business/alerts/$alert" params={at}>Cancel</Link></ButtonLink>
            </div>
          </>
        )
      }}
    </ForAlert>
  )
}
