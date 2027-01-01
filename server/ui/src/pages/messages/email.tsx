import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { flushSync } from "react-dom"
import { ask, Refusal, type EmailSettings, type Person } from "../../api"
import { Act } from "../../components/act"
import { Form, type Name } from "../../components/form"
import { Fact, Heading, Line, Lines, Panel, Part, Said, Warn } from "../../components/frame"
import { Bell, Bin, Check, Pencil, People, Send, Stop } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { TextField } from "../../components/ui/field"
import { PickField } from "../../components/ui/picker"
import { lastContact } from "../../format"
import { Beside, cancelTo, changedMessages, failed, ForMessages, Kept, NotSaved, Rule, toSettings, yours } from "./parts"
import { whyNoEmail } from "./words"

const up = <Link to="/settings/email">Email</Link>
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export function Email({ person }: { person: Person }) {
  return (
    <ForMessages up={toSettings} name="Email">
      {(all) => (all.email ? <Details person={person} email={all.email} /> : <Edit person={person} free={all.private_allowed} />)}
    </ForMessages>
  )
}

function Details({ person, email: e }: { person: Person; email: EmailSettings }) {
  const [sent, setSent] = useState(false)
  return (
    <>
      {!sent && <Said />}
      <div role="status" className="empty:hidden">
        {sent && !e.problem && (
          <p className="flex items-center gap-2.5 rounded-xl bg-tint px-4 py-3 font-medium text-green"><Check />Test sent to {person.email}. Check that it arrived, also in spam.</p>
        )}
      </div>
      <Heading title="Email" />
      {e.paused && <Warn>Email is paused since a backup was put back, so that a copy of your server sends nothing. Send a test to start it again.</Warn>}
      {e.problem && <Warn>The last test failed. {whyNoEmail(e).message}</Warn>}
      <Part title="What uses it">
        <Lines>
          <li>
            <Line icon={<People />} title="Staff invites" text="Email the link from PesaCast">
              <ButtonLink size="small"><Link to="/settings/staff/new">Invite</Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Bell />} title="Alerts" text="About payments that you choose, for each business" />
          </li>
        </Lines>
      </Part>
      <Part title="Details">
        <Panel>
          <dl>
            <Fact name="Mail server">{e.host}, port {e.port}</Fact>
            <Fact name="Sends from">{e.from_name ? `${e.from_name}, ${e.from}` : e.from}</Fact>
            <Fact name="Last test">{capital(lastContact(e.tested_at))}</Fact>
            <Fact name="Sent today">{e.sent_today}</Fact>
          </dl>
        </Panel>
      </Part>
      <Part title="Manage">
        <Lines>
          <li>
            <Line icon={<Send />} title="Send a test" text={`Goes to ${person.email}`} wide>
              <Act look="plain" size="small" act={async () => {
                setSent(false)
                await ask("post", "/api/settings/email/test").finally(changedMessages)
                setSent(true)
              }}>
                Send<span className="sr-only"> a test</span>
              </Act>
            </Line>
          </li>
          <li>
            <Line icon={<Pencil />} title="Change provider or details" text="The old one stays on until the new one passes a test">
              <ButtonLink size="small"><Link to="/settings/email/edit">Change</Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Bin />} title="Turn off email" text="Its password is deleted from this server">
              <ButtonLink size="small" look="dangerPlain"><Link to="/settings/email/off">Turn off</Link></ButtonLink>
            </Line>
          </li>
        </Lines>
      </Part>
    </>
  )
}

export function EditEmail({ person }: { person: Person }) {
  return (
    <ForMessages up={up} name="Email">
      {(all) => <Edit person={person} now={all.email} free={all.private_allowed} />}
    </ForMessages>
  )
}

const usual: Record<string, "starttls" | "tls"> = { "587": "starttls", "465": "tls" }
const ways = [{ value: "starttls", label: "STARTTLS" }, { value: "tls", label: "TLS from the start" }]
const shown: Name[] = ["host", "port", "security", "username", "password", "from_name", "from", "to"]

/** `free` says that the server may use an email server on its own network, where one without encryption is possible. */
function Edit({ person, now, free }: { person: Person; now?: EmailSettings; free: boolean }) {
  const go = useNavigate()
  const [v, set] = useState(() => ({
    host: now?.host ?? "", port: String(now?.port ?? 587), security: now?.security ?? "starttls", username: now?.username ?? "", password: "", from_name: now?.from_name ?? "", from: now?.from ?? "", to: person.email,
  }))
  const [other, setOther] = useState(!!now && usual[now.port] !== now.security)
  const [replace, setReplace] = useState(!now?.username)
  const [tries, setTries] = useState(0) // that failed
  const open = v.security === "none"
  return (
    <>
      <Heading title={now ? "Change email" : "Set up email"} text={now ? "The old details stay on until the new ones pass a test." : "Works with any provider that gives you SMTP details. Look for “SMTP” in its help pages."} />
      {tries > 0 && <NotSaved key={tries} kept={!!now} />}
      <Panel>
        <div className="p-5">
          <Form
            fields={[yours]}
            extraFields={shown}
            button="Send a test and save"
            cancel={cancelTo(now ? "/settings/email" : "/settings")}
            extra={(problem, edited) => {
              const field = (name: keyof typeof v) => ({ name, value: v[name], problem: problem(name), onEdit: (value: string) => (edited(), set((v) => ({ ...v, [name]: value }))), autoComplete: "off" })
              const plain = { autoCapitalize: "none", spellCheck: false }
              return (
                <>
                  <Beside>
                    <TextField {...field("host")} {...plain} label="Mail server" inputMode="url" autoFocus missing="Enter the mail server." />
                    <PickField
                      label="Port"
                      items={[{ value: "587", label: "587" }, { value: "465", label: "465" }, { value: "other", label: "Other" }]}
                      value={other ? "other" : v.port}
                      onPick={(port) => {
                        edited()
                        const security = usual[port]
                        setOther(!security)
                        if (security) set({ ...v, port, security })
                      }}
                    />
                  </Beside>
                  {other && (
                    <Beside>
                      <TextField {...field("port")} label="Port number" inputMode="numeric" missing="Enter the port." />
                      <PickField label="Encryption" hint="Your provider’s guide says which." items={free ? [...ways, { value: "none", label: "None, on your own network" }] : ways} value={v.security} onPick={(security) => (edited(), set({ ...v, security: security as typeof v.security }))} />
                    </Beside>
                  )}
                  {!open && (
                    <>
                      <TextField {...field("username")} {...plain} label="Username" hint="Often your whole email address." missing="Enter the username." />
                      {replace ? (
                        <TextField {...field("password")} label="Password" type="password" autoComplete="new-password" hint="Kept encrypted on your server. Some providers want an app password here." missing="Enter the password." />
                      ) : (
                        <Kept label="Password" replace={() => setReplace(true)} />
                      )}
                    </>
                  )}
                  <Rule />
                  <Beside>
                    <TextField {...field("from_name")} label="Name people see" required={false} maxLength={80} missing="" />
                    <TextField {...field("from")} {...plain} label="Send from" type="email" missing="Enter the address that emails come from." />
                  </Beside>
                  <Rule />
                  <TextField {...field("to")} {...plain} label="Send a test to" type="email" missing="Enter who gets the test." />
                </>
              )
            }}
            send={async (proof) => {
              try {
                const got = await ask("post", "/api/settings/email", { ...v, ...(open ? { username: "", password: "" } : {}), port: Number(v.port) || 0, ...proof })
                if (!got.ok) {
                  setTries((n) => n + 1)
                  throw failed(whyNoEmail(got))
                }
              } catch (error) {
                // The field has to be there before the form can point at it.
                if (error instanceof Refusal && error.field === "password") flushSync(() => setReplace(true))
                if (error instanceof Refusal && (error.field === "port" || error.field === "security")) flushSync(() => setOther(true))
                throw error
              }
              await changedMessages()
              await go({ to: "/settings/email", state: { said: `Test sent to ${v.to.trim()}. Check that it arrived, also in spam.` }, replace: true })
            }}
          />
        </div>
      </Panel>
      <p className="px-1 text-[13px] text-muted">It’s saved only if your provider takes the test.</p>
    </>
  )
}

export function TurnEmailOff() {
  const go = useNavigate()
  return (
    <ForMessages up={up} name="Email">
      {() => (
        <>
          <Heading title="Turn off email?" />
          <Lines>
            <li><Line icon={<Stop />} title="PesaCast sends no more emails" text="You pass on invites yourself again." /></li>
            <li><Line icon={<Bin />} title="The details and password are deleted" text="To turn it on again, you fill them in again." /></li>
          </Lines>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act look="danger" act={async () => {
              await ask("delete", "/api/settings/email")
              await go({ to: "/settings", state: { said: "Email is off." }, replace: true })
              await changedMessages()
            }}>
              Turn off email
            </Act>
            <ButtonLink look="raised">{cancelTo("/settings/email")}</ButtonLink>
          </div>
        </>
      )}
    </ForMessages>
  )
}
