import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { ask, type Business, type MadeLink, type Person, type Staff } from "../../api"
import { Act } from "../../components/act"
import { Form } from "../../components/form"
import { Heading, Line, Lines, Panel, Part, Up, Warn } from "../../components/frame"
import { Bin, Computer, Eye, Lock, Phone, Shield } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { count, dayName, firstName, inSentence } from "../../format"
import { role } from "../../roles"
import { people, queries } from "../../session"
import { Trouble } from "../states"
import { AccessFields, given, useAccess } from "./access"
import { PassOn } from "./link"

/** An owner's own. "Current password" could be read as that of the person the page is about. */
export const password = { name: "current" as const, label: "Your password", type: "password", autoComplete: "current-password", missing: "Enter your password." }

/** Finds who the address is about, for their page and for each change to them. */
function ForPerson({ deeper, children }: { deeper?: boolean; children: (p: Staff, at: { person: string }) => ReactNode }) {
  const { person = "" } = useParams({ strict: false })
  const found = useQuery(people)
  const p = found.data?.people.find((p) => p.id === person)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>
        {deeper && p ? (
          <Link to="/settings/staff/$person" params={{ person }}>{p.name}</Link>
        ) : (
          <Link to="/settings/staff">Staff</Link>
        )}
      </Up>
      {p ? (
        children(p, { person })
      ) : found.data ? (
        <Title>This person is not here</Title>
      ) : found.error ? (
        <>
          <Title unseen>Staff</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

export function OnePerson({ person: you }: { person: Person }) {
  return (
    <ForPerson>
      {(p, at) => (
        <>
          <Heading title={p.name} text={p.email} />
          <Part title={p.id === you.id ? "What you can see" : "What they can see"}>
            <Lines>
              <li>
                <Line icon={<Eye />} title={role(p.role).name} text={role(p.role).hint}>
                  {p.id !== you.id && (
                    <ButtonLink size="small">
                      <Link to="/settings/staff/$person/access" params={at}>Change</Link>
                    </ButtonLink>
                  )}
                </Line>
              </li>
              {p.businesses.map((b) => (
                <li key={b.id}>
                  <Line icon={<Phone />} title={b.name} text={b.every_number ? "Every number" : count(b.numbers.length, "number")} />
                </li>
              ))}
            </Lines>
          </Part>
          {p.id === you.id ? (
            <p className="px-1 text-muted">
              Change your name, email and password in{" "}
              <Link to="/account" className="font-medium text-accent underline underline-offset-2">your account</Link>. Only another owner can change your role or remove you.
            </p>
          ) : (
            <>
              <Part title="Manage">
                <Lines>
                  <li>
                    <Line icon={<Lock />} title="Password" text="Make a link that sets a new one">
                      <ButtonLink size="small">
                        <Link to="/settings/staff/$person/password" params={at}>Make link</Link>
                      </ButtonLink>
                    </Line>
                  </li>
                  <li>
                    <Line icon={<Shield />} title={secondStep(p)} text={hasSecond(p) ? "Reset if they lost their phone and codes" : p.to_set_up ? "They see how to set up two-step or a passkey" : "No two-step sign-in or passkey"}>
                      {hasSecond(p) && (
                        <ButtonLink size="small">
                          <Link to="/settings/staff/$person/sign-in" params={at}>Reset<span className="sr-only"> how they sign in</span></Link>
                        </ButtonLink>
                      )}
                    </Line>
                  </li>
                  <li>
                    <Line icon={<Computer />} title={p.used_at ? "Signed in" : "Not signed in"} text={p.used_at && `Last used ${inSentence(dayName(p.used_at))}`}>
                      {p.used_at && (
                        <Act
                          look="plain"
                          size="small"
                          act={async () => {
                            await ask("delete", "/api/people/{person}/devices", undefined, { in: at })
                            await queries.invalidateQueries(people)
                          }}
                        >
                          Sign out
                        </Act>
                      )}
                    </Line>
                  </li>
                  <li>
                    <Line icon={<Bin />} title="Remove" text="They lose access at once">
                      <ButtonLink size="small" look="dangerPlain">
                        <Link to="/settings/staff/$person/remove" params={at}>Remove</Link>
                      </ButtonLink>
                    </Line>
                  </li>
                </Lines>
              </Part>
              <p className="px-1 text-[13px] text-muted">Changes count at once, also on pages they have open.</p>
            </>
          )}
        </>
      )}
    </ForPerson>
  )
}

export function ChangeAccess({ all }: { all: Business[] }) {
  return <ForPerson deeper>{(p) => <Change key={p.id} of={p} all={all} />}</ForPerson>
}

function Change({ of: p, all }: { of: Staff; all: Business[] }) {
  const [access, setAccess] = useAccess(all, p)
  const go = useNavigate()
  const at = { person: p.id }
  return (
    <>
      <Heading title={`Change what ${p.name} can see`} text="It counts at once." />
      <Panel>
        <div className="p-5">
          <Form
            fields={[password]}
            extra={(problem, edited) => (
              <AccessFields
                all={all}
                value={access}
                set={(next) => {
                  setAccess(next)
                  edited()
                }}
                problem={problem("businesses") ?? problem("numbers")}
              />
            )}
            button="Save"
            cancel={<Link to="/settings/staff/$person" params={at}>Cancel</Link>}
            send={async (form) => {
              await ask("patch", "/api/people/{person}", { ...form, ...given(access) }, { in: at })
              await queries.invalidateQueries(people)
              await go({ to: "/settings/staff", state: { said: `Changed what ${p.name} can see.` }, replace: true })
            }}
          />
        </div>
      </Panel>
    </>
  )
}

export function NewPassword() {
  const [link, setLink] = useState<MadeLink>()
  return (
    <ForPerson deeper>
      {(p, at) =>
        link ? (
          <PassOn to={p.name} link={link} gives="A new password" />
        ) : (
          <>
            <Heading title="Make a password link" text={`${p.name} sets a new password with it. An earlier link stops working.`} />
            <Panel>
              <div className="p-5">
                <Form
                  fields={[password]}
                  button="Make link"
                  cancel={<Link to="/settings/staff/$person" params={at}>Cancel</Link>}
                  send={async (form) => setLink(await ask("post", "/api/people/{person}/reset", form, { in: at }))}
                />
              </div>
            </Panel>
          </>
        )
      }
    </ForPerson>
  )
}

const hasSecond = (p: Staff) => p.two_step || p.passkeys > 0

function secondStep(p: Staff) {
  const has = [p.two_step && "two-step on", p.passkeys > 0 && count(p.passkeys, "passkey")].filter(Boolean).join(", ")
  return has ? has.charAt(0).toUpperCase() + has.slice(1) : p.to_set_up ? "Not set up yet" : "Only a password"
}

/** For someone who lost their phone, and with it the ways to sign in. */
export function ResetSecond() {
  const go = useNavigate()
  return (
    <ForPerson deeper>
      {(p, at) => {
        const name = firstName(p.name)
        return (
          <>
            <Heading title={`Reset how ${name} signs in?`} text={`This removes ${name}’s passkeys, authenticator app and recovery codes. ${name} signs in with a password, then sets them up again.`} />
            <Warn>Check that it’s really {name} asking. Call them, or ask in person.</Warn>
            <Panel>
              <div className="p-5">
                <Form
                  fields={[password]}
                  button="Reset"
                  look="danger"
                  cancel={<Link to="/settings/staff/$person" params={at}>Cancel</Link>}
                  send={async (form) => {
                    await ask("post", "/api/people/{person}/second-step", form, { in: at })
                    await queries.invalidateQueries(people)
                    await go({ to: "/settings/staff", state: { said: `${name} can sign in with a password alone.` }, replace: true })
                  }}
                />
              </div>
            </Panel>
          </>
        )
      }}
    </ForPerson>
  )
}

export function RemovePerson({ all }: { all: Business[] }) {
  const go = useNavigate()
  return (
    <ForPerson deeper>
      {(p, at) => (
        <>
          <Heading title={`Remove ${p.name}?`} text={`${firstName(p.name)} is signed out at once. What they did stays in the activity log.`} />
          {p.phones.length > 0 && (
            <Part title={`Phones ${firstName(p.name)} connected`}>
              <Lines label="Phones they connected">
                {p.phones.map((n) => (
                  <li key={n.id}>
                    <Line icon={<Phone />} title={n.name} text={all.find((b) => b.id === n.business)?.name} />
                  </li>
                ))}
              </Lines>
              <p className="px-1 text-[13px] text-muted">{firstName(p.name)} saw the secret details of these phones. They keep working after you remove {firstName(p.name)}, so no payment is lost. Connect each one again soon after.</p>
            </Part>
          )}
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act
              look="danger"
              act={async () => {
                await ask("delete", "/api/people/{person}", undefined, { in: at })
                await go({ to: "/settings/staff", state: { said: `${p.name} was removed.` }, replace: true })
                await queries.invalidateQueries(people)
              }}
            >
              Remove {firstName(p.name)}
            </Act>
            <ButtonLink look="raised">
              <Link to="/settings/staff/$person" params={at}>Cancel</Link>
            </ButtonLink>
          </div>
        </>
      )}
    </ForPerson>
  )
}
