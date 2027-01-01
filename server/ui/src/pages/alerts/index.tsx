import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { ask, Refusal, type Alert, type Alerts as All, type Business, type Recipient, type TillNumber } from "../../api"
import { Act } from "../../components/act"
import { Caution, Heading, Line, Lines, Panel, Part, Said, Up, Warn } from "../../components/frame"
import { History, Mail, Message, Money, Next, Plus, Send, Shop } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { Switch } from "../../components/ui/switch"
import { alerts, changed, numbers, useLive } from "../../payments"
import { Trouble } from "../states"
import { kindName, note, only, people, sentence, together, trouble, type Kind } from "./words"

/** Loads the alerts of a business, for each page about them. */
export function ForAlerts({ business, up, name, children }: { business: string; up?: ReactNode; name: string; children: (all: All) => ReactNode }) {
  const found = useQuery(alerts(business))
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      {up}
      {found.data ? (
        children(found.data)
      ) : found.error ? (
        <>
          <Title unseen>{name}</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading alerts" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

export const ToAlerts = ({ business }: { business: string }) => (
  <Up>
    <Link to="/b/$business/alerts" params={{ business }}>Alerts</Link>
  </Up>
)

const kinds: Kind[] = ["sms", "email"]
const settings = { sms: "/settings/sms", email: "/settings/email" } as const

/** Says what keeps messages of these kinds from going out. */
export function Stopped({ all, of }: { all: All; of: Kind[] }) {
  return kinds.map((kind) => {
    const wrong = of.includes(kind) && trouble(all, kind)
    return (
      wrong && (
        <Warn key={kind}>
          <strong className="block font-semibold">{wrong.title}</strong>
          <span className="block">{wrong.text}</span>
          <Link to={settings[kind]} className="-mb-2.5 inline-flex min-h-11 items-center font-semibold underline underline-offset-2">Check {kindName[kind]} settings</Link>
        </Warn>
      )
    )
  })
}

export function Alerts({ business: { id: business } }: { business: Business }) {
  useLive(business)
  const own = useQuery(numbers(business))
  return (
    <ForAlerts business={business} name="Alerts">
      {(all) =>
        all.alerts.length > 0 ? (
          <>
            <Said />
            <Stopped all={all} of={kinds.filter((k) => all.alerts.some((a) => !a.paused && people(a, all.recipients).some((r) => r.kind === k)))} />
            <Heading title="Alerts" beside>
              <ButtonLink look="raised" size="small">
                <Link to="/b/$business/alerts/new" params={{ business }}>
                  <Plus />
                  Add Alert
                </Link>
              </ButtonLink>
            </Heading>
            <Lines label="Alerts">
              {all.alerts.map((a) => (
                <li key={a.id}>
                  <Row alert={a} all={all} business={business} numbers={own.data} />
                </li>
              ))}
            </Lines>
            <SentToday all={all} />
            <Who all={all} business={business} />
            <Caution />
          </>
        ) : !all.sms.daily_limit && !all.email.daily_limit ? (
          <SetUpFirst />
        ) : (
          <>
            <Said />
            <Heading title="Alerts" text={`${together(kinds.filter((k) => all[k].daily_limit).map((k) => kindName[k])).replace(/^email/, "Email")} ${all.sms.daily_limit && all.email.daily_limit ? "work" : "works"}. What do you want to know about?`} />
            <Stopped all={all} of={kinds.filter((k) => all[k].daily_limit)} />
            <Starts business={business} />
            <Missing all={all} />
            {all.recipients.length > 0 && <Who all={all} business={business} />}
          </>
        )
      }
    </ForAlerts>
  )
}

function Row({ alert: a, all, business, numbers }: { alert: Alert; all: All; business: string; numbers?: TillNumber[] }) {
  const [state, setState] = useState({ busy: false, problem: "" })
  const to = people(a, all.recipients)
  const now = note(a, to)
  async function flip(on: boolean) {
    setState({ busy: true, problem: "" })
    try {
      await ask("post", `/api/businesses/{business}/alerts/{alert}/${on ? "start" : "pause"}`, undefined, { in: { business, alert: a.id } })
      await changed(business)
      setState({ busy: false, problem: "" })
    } catch (error) {
      setState({ busy: false, problem: error instanceof Refusal ? error.message : "Something went wrong. Try again." })
    }
  }
  return (
    <div className="flex items-center gap-3.5 pr-4 hover:bg-fill/50">
      <div className="min-w-0 flex-1">
        <Link to="/b/$business/alerts/$alert" params={{ business, alert: a.id }} className="block py-3.5 pl-4 -outline-offset-3">
          <span className="block font-semibold wrap-anywhere">{a.name}</span>
          <span className="block text-sm text-muted wrap-anywhere">{sentence(only(a), to, numbers)}</span>
          <span className={`mt-1 block text-[13px] ${now.bad ? "font-medium text-warn" : "text-muted"}`}>{now.text}</span>
        </Link>
        <p role="alert" className="pb-3.5 pl-4 text-sm text-bad empty:hidden">{state.problem}</p>
      </div>
      <Switch label={a.name} on={!a.paused} busy={state.busy} onFlip={(on) => void flip(on)} />
    </div>
  )
}

const many = (n: number) => n.toLocaleString("en-US")

function SentToday({ all }: { all: All }) {
  return (
    <Part title="Sent today, by all alerts">
      <Lines>
        {kinds.filter((k) => all[k].daily_limit).map((kind) => {
          const { sent_today: sent, daily_limit: most } = all[kind]
          const near = sent >= most * 0.8, what = kind === "sms" ? "SMS" : "emails"
          return (
            <li key={kind} className="flex items-center gap-3.5 px-4 py-3">
              <span className={`grid size-10 flex-none place-items-center rounded-xl ${near ? "bg-warn-tint text-warn" : "bg-fill"}`}>{kind === "sms" ? <Message /> : <Mail />}</span>
              <div className="min-w-0 flex-1">
                <p className="font-medium">{many(sent)} of {many(most)} {what}</p>
                <div aria-hidden className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-track">
                  <div className={`h-full rounded-full ${near ? "bg-warn" : "bg-bar"}`} style={{ width: `${Math.min(100, (sent / most) * 100)}%` }} />
                </div>
                {near && <p className="mt-1.5 text-[13px] text-warn">{sent >= most ? `The limit is reached. Alerts send no more ${what} until midnight.` : `Close to the limit. At ${many(most)}, alerts send no more ${what} until midnight.`}</p>}
              </div>
              {kind === "sms" && (
                <ButtonLink size="small">
                  <Link to="/settings/sms/limit">Change<span className="sr-only"> the SMS limit</span></Link>
                </ButtonLink>
              )}
            </li>
          )
        })}
      </Lines>
      <Missing all={all} />
    </Part>
  )
}

/** A way to send that is not set up. */
function Missing({ all }: { all: All }) {
  const kind = kinds.find((k) => !all[k].daily_limit)
  return (
    kind && (
      <p className="px-1 text-[13px] text-muted">
        Alerts can send {kind === "sms" ? "email" : "SMS"} now. For {kindName[kind]} too,{" "}
        <Link to={settings[kind]} className="font-medium text-accent underline underline-offset-2">set up {kindName[kind]}</Link>.
      </p>
    )
  )
}

function Who({ all, business }: { all: All; business: string }) {
  return (
    <Part title="Who can get alerts">
      <Lines label="Who can get alerts">
        {all.recipients.map((r) => (
          <li key={r.id}>
            <Line icon={r.kind === "sms" ? <Message /> : <Mail />} title={r.name} text={r.address}>
              <ButtonLink size="small" look="dangerPlain">
                <Link to="/b/$business/alerts/people/$recipient/remove" params={{ business, recipient: r.id }}>
                  Remove<span className="sr-only"> {r.name}, {kindName[r.kind]}</span>
                </Link>
              </ButtonLink>
            </Line>
          </li>
        ))}
      </Lines>
    </Part>
  )
}

const starts: [start: string, icon: ReactNode, name: string, text: string][] = [
  ["large", <Money />, "Large payment", "At least an amount that you choose"],
  ["late", <History />, "Payment after closing time", "Between hours that you choose"],
  ["till", <Shop />, "Every till payment", "So that the counter knows at once"],
  ["out", <Send />, "Money went out", "Sent, paid or withdrawn"],
]

function Starts({ business }: { business: string }) {
  return (
    <>
      <Lines label="Ways to start">
        {starts.map(([start, icon, name, text]) => (
          <li key={start}>
            <Link to="/b/$business/alerts/new/$start" params={{ business, start }} className="block -outline-offset-3 hover:bg-fill/50">
              <Line icon={icon} title={name} text={text}>
                <span className="text-muted"><Next /></span>
              </Line>
            </Link>
          </li>
        ))}
      </Lines>
      <div className="flex *:w-auto">
        <ButtonLink look="raised" size="small">
          <Link to="/b/$business/alerts/new/$start" params={{ business, start: "other" }}>
            <Plus />
            Something else
          </Link>
        </ButtonLink>
      </div>
    </>
  )
}

export function SetUpFirst() {
  return (
    <>
      <Heading title="Alerts" text="Get a message when a payment arrives." />
      <Panel label="Connect email or SMS">
        <div className="px-4.5 pt-5.5 pb-4.5">
          <h2 className="text-lg leading-snug font-semibold tracking-[-0.01em]">First, connect email or SMS</h2>
          <p className="mt-1 text-muted">Messages go out through an account of yours. One is enough to start.</p>
        </div>
        <ul className="divide-y divide-line border-t border-line">
          <li>
            <Line icon={<Mail />} wide title="Email" text="Start here if you already have a mail account for your business. Have its password ready.">
              <ButtonLink size="small" look="main"><Link to="/settings/email">Set up<span className="sr-only"> email</span></Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Message />} wide title="SMS" text="You need an account with an SMS company. It charges for each message.">
              <ButtonLink size="small"><Link to="/settings/sms">Set up<span className="sr-only"> SMS</span></Link></ButtonLink>
            </Line>
          </li>
        </ul>
      </Panel>
    </>
  )
}

export function ChooseAlert({ business: { id: business } }: { business: Business }) {
  return (
    <ForAlerts business={business} name="Add an alert" up={<ToAlerts business={business} />}>
      {(all) =>
        all.sms.daily_limit || all.email.daily_limit ? (
          <>
            <Heading title="Add an alert" text="What do you want to know about?" />
            <Starts business={business} />
          </>
        ) : (
          <SetUpFirst />
        )
      }
    </ForAlerts>
  )
}

/** What someone's removal does to the alerts that send to them. */
function losing(r: Recipient, all: All) {
  const theirs = all.alerts.filter((a) => a.actions.some((x) => x.recipient === r.id))
  return { theirs, off: theirs.filter((a) => a.actions.length === 1) }
}

export function RemoveRecipient({ business: { id: business } }: { business: Business }) {
  const go = useNavigate()
  const { recipient = "" } = useParams({ strict: false })
  return (
    <ForAlerts business={business} name="Remove someone" up={<ToAlerts business={business} />}>
      {(all) => {
        const r = all.recipients.find((x) => x.id === recipient)
        if (!r) return <Title>This person is not here</Title>
        const { theirs, off } = losing(r, all)
        return (
          <>
            <Heading title={`Remove ${r.name}?`} text={`${r.address} gets no more ${r.kind === "sms" ? "SMS" : "emails"} from alerts.${theirs.length ? "" : " No alert sends to it now."}`} />
            {theirs.length > 0 && (
              <Lines label="Alerts that send to them">
                {theirs.map((a) => (
                  <li key={a.id}>
                    <Line icon={<Send />} warn={off.includes(a)} title={a.name} text={off.includes(a) ? "Is turned off, because nobody else gets it" : "Goes on for the others"} />
                  </li>
                ))}
              </Lines>
            )}
            <div className="flex flex-wrap gap-2.5 *:w-auto">
              <Act
                look="danger"
                act={async () => {
                  await ask("delete", "/api/businesses/{business}/recipients/{recipient}", undefined, { in: { business, recipient } })
                  await go({ to: "/b/$business/alerts", params: { business }, state: { said: `${r.name} was removed.` }, replace: true })
                  await changed(business)
                }}
              >
                Remove {r.name}
              </Act>
              <ButtonLink look="raised"><Link to="/b/$business/alerts" params={{ business }}>Cancel</Link></ButtonLink>
            </div>
          </>
        )
      }}
    </ForAlerts>
  )
}
