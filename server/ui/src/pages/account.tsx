import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import type { ComponentProps, ReactNode } from "react"
import { ask, type Person } from "../api"
import { Act } from "../components/act"
import { Form } from "../components/form"
import { Heading, Initials, Line, Lines, Panel, Part, Said, Up } from "../components/frame"
import { Computer, Lock, Mail, Phone } from "../components/icons"
import { ButtonLink } from "../components/ui/button"
import { dayName, inSentence } from "../format"
import { devices, leave, queries, session } from "../session"
import { SigningIn } from "./second"
import { Trouble } from "./states"

export function Account({ person }: { person: Person }) {
  const signedIn = useQuery(devices)
  const again = () => queries.invalidateQueries(devices)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Said />
      <Heading title="Your account" />
      <Part title="Profile">
        <Lines>
          <li>
            <Line icon={<Initials name={person.name} />} title="Name" text={person.name}>
              <ButtonLink size="small">
                <Link to="/account/name">Edit<span className="sr-only"> name</span></Link>
              </ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Mail />} title="Email" text={person.email}>
              <ButtonLink size="small">
                <Link to="/account/email">Edit<span className="sr-only"> email</span></Link>
              </ButtonLink>
            </Line>
          </li>
        </Lines>
      </Part>
      <SigningIn
        password={
          <Line icon={<Lock />} title="Password" text="Used with your email to sign in">
            <ButtonLink size="small">
              <Link to="/account/password">Change<span className="sr-only"> password</span></Link>
            </ButtonLink>
          </Line>
        }
      />
      <Part title="Where you’re signed in">
        {signedIn.data ? (
          <>
            <Lines>
              {signedIn.data.map((d) => (
                <li key={d.id}>
                  <Line icon={/iPhone|iPad|Android/.test(d.name) ? <Phone /> : <Computer />} title={d.name} text={d.this ? "This device" : `Last used ${inSentence(dayName(d.used_at))}`}>
                    <Act
                      look="plain"
                      size="small"
                      act={async () => {
                        if (d.this) return leave()
                        await ask("delete", "/api/account/devices/{device}", undefined, { in: { device: d.id } })
                        await again()
                      }}
                    >
                      Sign out<span className="sr-only"> {d.this ? "this device" : d.name}</span>
                    </Act>
                  </Line>
                </li>
              ))}
            </Lines>
            {signedIn.data.length > 1 && (
              <div className="flex flex-wrap *:w-auto">
                <Act
                  look="raised"
                  act={async () => {
                    await ask("delete", "/api/account/devices")
                    await again()
                  }}
                >
                  Sign out all others
                </Act>
              </div>
            )}
          </>
        ) : signedIn.error ? (
          <Trouble error={signedIn.error} again={() => void signedIn.refetch()} />
        ) : (
          <div role="status" aria-label="Loading devices" className="wait bone h-[68px] rounded-2xl" />
        )}
      </Part>
    </main>
  )
}

const current = { name: "current" as const, label: "Current password", type: "password", autoComplete: "current-password", missing: "Enter your current password." }

function Change({ title, text, children }: { title: string; text?: string; children: ReactNode }) {
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/account">Your account</Link>
      </Up>
      <Heading title={title} text={text} />
      <Panel>
        <div className="p-5">{children}</div>
      </Panel>
    </main>
  )
}

/** Goes back with a word about it, and lets the page ask again who you are. */
function useDone() {
  const go = useNavigate()
  return async (said: string) => {
    await queries.invalidateQueries(session)
    await go({ to: "/account", state: { said }, replace: true })
  }
}

const cancel: ComponentProps<typeof Form>["cancel"] = <Link to="/account">Cancel</Link>

export function ChangeName({ person }: { person: Person }) {
  const done = useDone()
  return (
    <Change title="Change your name">
      <Form
        fields={[{ name: "name", label: "Name", autoComplete: "name", defaultValue: person.name, maxLength: 80, missing: "Enter your name." }]}
        button="Save"
        cancel={cancel}
        send={async (form) => {
          await ask("patch", "/api/account", form)
          await done("Name changed.")
        }}
      />
    </Change>
  )
}

export function ChangeEmail({ person }: { person: Person }) {
  const done = useDone()
  return (
    <Change title="Change your email" text="You sign in with it.">
      <Form
        fields={[{ name: "email", label: "New email", type: "email", autoComplete: "email", defaultValue: person.email, missing: "Enter your email." }, current]}
        button="Save"
        cancel={cancel}
        send={async (form) => {
          await ask("post", "/api/account/email", form)
          await done("Email changed. Use it the next time you sign in.")
        }}
      />
    </Change>
  )
}

export function ChangePassword({ person }: { person: Person }) {
  const done = useDone()
  return (
    <Change title="Change your password" text="This signs you out on your other devices.">
      <Form
        fields={[current, { name: "password", label: "New password", type: "password", autoComplete: "new-password", hint: "At least 12 characters. Try a few words in a row.", missing: "Choose a password." }]}
        button="Change password"
        cancel={cancel}
        send={async (form) => {
          await ask("post", "/api/account/password", form)
          await done("Password changed. Your other devices are signed out.")
        }}
      >
        {/* So that a password manager saves the new password for the right account. */}
        <input type="text" autoComplete="username" value={person.email} readOnly hidden />
      </Form>
    </Change>
  )
}
