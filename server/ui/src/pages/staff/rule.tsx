import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { ask, type People, type Settings } from "../../api"
import { Form } from "../../components/form"
import { Heading, Line, Lines, Panel, Part, Up } from "../../components/frame"
import { History, Shield } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { Picker } from "../../components/ui/picker"
import { count, firstName } from "../../format"
import { role } from "../../roles"
import { people, queries, session, settings } from "../../session"
import { Trouble } from "../states"
import { password } from "./person"

const waitingFor = (all: People) => all.people.filter((p) => p.to_set_up)

/** Whether owners and managers need more than a password, on the page about staff. */
export function SaferSignIn({ all }: { all: People }) {
  const on = all.second_step_needed
  const lasts = useQuery(settings).data?.sign_ins
  const [one, ...more] = waitingFor(all)
  return (
    <Part title="Safer sign-in">
      <Lines label="Safer sign-in">
        <li>
        <Line
          icon={<Shield />}
          title="More than a password"
          text={!on ? "Make owners and managers use two-step or a passkey" : `On for owners and managers${one ? `. ${more.length ? `${more.length + 1} people have` : `${firstName(one.name)} has`} not set it up yet` : ""}`}
        >
          <ButtonLink size="small">
            <Link to="/settings/staff/rule">
              Turn {on ? "off" : "on"}
              <span className="sr-only"> asking for more than a password</span>
            </Link>
          </ButtonLink>
        </Line>
        </li>
        <li>
          <Line icon={<History />} title="How long sign-ins last" text={lasts && `${count(lasts.days, "day")}. On shared devices, ${count(lasts.shared_hours, "hour")}`}>
            <ButtonLink size="small">
              <Link to="/settings/staff/how-long">
                Change<span className="sr-only"> how long sign-ins last</span>
              </Link>
            </ButtonLink>
          </Line>
        </li>
      </Lines>
    </Part>
  )
}

/** The choices, and the one that is set if it is another. */
const choices = (all: number[], now: number, unit: string) => [...new Set([...all, now])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: count(n, unit) }))

export function HowLong() {
  const now = useQuery(settings)
  if (!now.data) return now.error ? <Trouble error={now.error} again={() => void now.refetch()} /> : null
  return <ChangeHowLong now={now.data.sign_ins} />
}

function ChangeHowLong({ now }: { now: Settings["sign_ins"] }) {
  const [days, setDays] = useState(now.days)
  const [hours, setHours] = useState(now.shared_hours)
  const go = useNavigate()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>
        <Link to="/settings/staff">Staff</Link>
      </Up>
      <Heading title="How long sign-ins last" text="After this, people sign in again. It counts at once, so some may be signed out now, and so may you." />
      <Panel>
        <div className="p-5">
          <Form
            fields={[password]}
            extra={() => (
              <div className="grid gap-4">
                <Choice title="On people’s own devices" hint="Also ends after 30 days without use">
                  <Picker label="On people’s own devices" items={choices([1, 7, 14, 30, 60, 90], now.days, "day")} value={String(days)} onPick={(n) => setDays(Number(n))} />
                </Choice>
                <Choice title="On shared devices" hint="For whoever ticks “This is a shared device”">
                  <Picker label="On shared devices" items={choices([1, 2, 4, 6, 8, 10, 12, 24], now.shared_hours, "hour")} value={String(hours)} onPick={(n) => setHours(Number(n))} />
                </Choice>
              </div>
            )}
            button="Save"
            cancel={<Link to="/settings/staff">Cancel</Link>}
            send={async (form) => {
              await ask("post", "/api/settings/sign-ins", { ...form, days, shared_hours: hours })
              await queries.invalidateQueries(settings)
              await go({ to: "/settings/staff", state: { said: "Saved how long sign-ins last." }, replace: true })
            }}
          />
        </div>
      </Panel>
    </main>
  )
}

const Choice = ({ title, hint, children }: { title: string; hint: string; children: ReactNode }) => (
  <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
    <div>
      <p className="font-medium">{title}</p>
      <p className="text-[13px] text-muted">{hint}</p>
    </div>
    {children}
  </div>
)

export function Rule() {
  const all = useQuery(people)
  const you = useQuery(session)
  const go = useNavigate()
  if (!all.data || !you.data) return all.error ? <Trouble error={all.error} again={() => void all.refetch()} /> : null
  const on = all.data.second_step_needed
  // Before it is on, nobody has to do anything: this is who would.
  const missing = all.data.people.filter((p) => (p.role === "owner" || p.role === "manager") && !p.two_step && !p.passkeys)
  const [one, ...more] = missing
  const ready = on || you.data.two_step || you.data.passkey
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>
        <Link to="/settings/staff">Staff</Link>
      </Up>
      <Heading
        title={on ? "Let a password be enough?" : "Ask for more than a password?"}
        text={on ? "Owners and managers can then turn off two-step sign-in and passkeys. What they have now stays on." : "Owners and managers then need two-step sign-in or a passkey. Finance and viewers can choose."}
      />
      {!ready ? (
        <Panel>
          <div className="grid gap-4 p-5">
            <p>Set up two-step sign-in or a passkey for yourself first, so that you don’t lock yourself out.</p>
            <div className="flex flex-wrap *:w-auto">
              <ButtonLink look="main">
                <Link to="/account">Go to your account</Link>
              </ButtonLink>
            </div>
          </div>
        </Panel>
      ) : (
        <>
          {!on && one && (
            <Part title="Not set up yet">
              <Lines label="Not set up yet">
                {missing.map((p) => (
                  <li key={p.id}>
                    <Line initials={p.name} title={p.name} text={role(p.role).name} />
                  </li>
                ))}
              </Lines>
              <p className="px-1 text-[13px] text-muted">{more.length ? "They" : firstName(one.name)} can’t open payments until this is done. PesaCast shows how, right away.</p>
            </Part>
          )}
          <Panel>
            <div className="p-5">
              <Form
                fields={[password]}
                button={on ? "Turn off" : "Turn on"}
                look={on ? "danger" : "main"}
                cancel={<Link to="/settings/staff">Cancel</Link>}
                send={async (form) => {
                  await ask("post", "/api/settings/second-step", { ...form, needed: !on })
                  await queries.invalidateQueries(people)
                  await go({ to: "/settings/staff", state: { said: on ? "A password is enough again." : "Owners and managers now need more than a password." }, replace: true })
                }}
              />
            </div>
          </Panel>
        </>
      )}
    </main>
  )
}
