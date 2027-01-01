import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState } from "react"
import { flushSync } from "react-dom"
import { ask, Refusal, type Messages, type SMSSettings } from "../../api"
import { Act } from "../../components/act"
import { Form, type Name } from "../../components/form"
import { Fact, Heading, Line, Lines, Panel, Part, Said, Warn } from "../../components/frame"
import { Bell, Bin, Message, Pencil, Send, Shop, Stop } from "../../components/icons"
import { Title } from "../../components/page"
import { ButtonLink } from "../../components/ui/button"
import { TextArea, TextField } from "../../components/ui/field"
import { PickField } from "../../components/ui/picker"
import { RadioRows } from "../../components/ui/radio"
import { lastContact } from "../../format"
import { Beside, cancelTo, changedMessages, failed, ForMessages, Kept, More, NotSaved, Request, Rule, toSettings, yours } from "./parts"
import { nearLimit, whyNoSMS } from "./words"

const up = <Link to="/settings/sms">SMS</Link>
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const many = (n: number) => n.toLocaleString("en-US")

export function SMS() {
  return (
    <ForMessages up={toSettings} name="SMS">
      {(all) => (all.sms ? <Details all={all} sms={all.sms} /> : <Edit />)}
    </ForMessages>
  )
}

function Details({ all, sms: s }: { all: Messages; sms: SMSSettings }) {
  const named = s.body.includes("{sender}")
  const near = nearLimit(s)
  return (
    <>
      <Said />
      <Heading title="SMS" />
      {s.paused && <Warn>SMS is paused since a backup was put back, so that a copy of your server sends nothing. Send a test to start it again.</Warn>}
      {s.problem && <Warn>The last test failed. {whyNoSMS(s, s).message}</Warn>}
      {near && <Warn>{near}. {s.sent_today >= s.daily_limit ? "No more SMS go out until midnight, unless you raise the limit." : "Raise the limit if you need more."}</Warn>}
      <Part title="What uses it">
        <Panel>
          <Line icon={<Bell />} title="Alerts" text="About payments that you choose, for each business" />
        </Panel>
      </Part>
      {named && (
        <Part title="Sender names">
          <Lines label="Sender names">
            {all.senders.map((b) => (
              <li key={b.id}>
                <Line icon={<Shop />} title={b.name} text={b.sender || `${s.sender}, like the server`}>
                  <ButtonLink size="small">
                    <Link to="/settings/sms/sender/$business" params={{ business: b.id }}>Change<span className="sr-only"> the sender name of {b.name}</span></Link>
                  </ButtonLink>
                </Line>
              </li>
            ))}
          </Lines>
          <p className="px-1 text-[13px] text-muted">Your provider has to allow each name first.</p>
        </Part>
      )}
      <Part title="Details">
        <Panel>
          <dl>
            <Fact name="Address">{new URL(s.url).hostname}</Fact>
            <Fact name="Last test">{capital(lastContact(s.tested_at))}</Fact>
            <Fact name="Sent today">{many(s.sent_today)}, with a limit of {many(s.daily_limit)}</Fact>
          </dl>
        </Panel>
      </Part>
      <Part title="Manage">
        <Lines>
          <li>
            <Line icon={<Send />} title="Send a test" text="You choose who gets it">
              <ButtonLink size="small"><Link to="/settings/sms/test">Send<span className="sr-only"> a test</span></Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Message />} title="Daily limit" text={`At most ${many(s.daily_limit)} SMS a day`}>
              <ButtonLink size="small"><Link to="/settings/sms/limit">Change<span className="sr-only"> the daily limit</span></Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Pencil />} title="Change provider or details" text="The old one stays on until the new one passes a test">
              <ButtonLink size="small"><Link to="/settings/sms/edit">Change<span className="sr-only"> provider or details</span></Link></ButtonLink>
            </Line>
          </li>
          <li>
            <Line icon={<Bin />} title="Turn off SMS" text={`Its ${s.sign_in} is deleted from this server`}>
              <ButtonLink size="small" look="dangerPlain"><Link to="/settings/sms/off">Turn off</Link></ButtonLink>
            </Line>
          </li>
        </Lines>
      </Part>
    </>
  )
}

export function ChangeSMS() {
  return (
    <ForMessages up={up} name="SMS">
      {(all) => <Edit now={all.sms} />}
    </ForMessages>
  )
}

const example = '{\n  "phone": "{to}",\n  "message": "{text}",\n  "sender": "{sender}"\n}'
const options: Name[] = ["key_in", "header", "header_value", "numbers", "daily_limit", "success_field", "success_is"]
const shown: Name[] = ["url", "sign_in", "username", "password", "key", "body", "sender", "to", ...options]
const Mark = ({ children }: { children: string }) => <code className="font-mono text-[13px]">{children}</code>
const testTo = { name: "to" as const, label: "Send a test to", hint: "Your provider charges for this message.", type: "tel", inputMode: "tel" as const, autoComplete: "off", missing: "Enter a mobile number, like 0712 345 678." }

function Edit({ now }: { now?: SMSSettings }) {
  const go = useNavigate()
  const [v, set] = useState(() => ({
    url: now?.url ?? "", sign_in: now?.sign_in ?? "key", key: "", username: now?.username ?? "", password: "", key_in: now?.key_in ?? "header", header: now?.header || "Authorization", header_value: now?.header_value || "Bearer {key}",
    format: now?.format ?? "json", body: now?.body ?? example, sender: now?.sender ?? "", success_field: now?.success_field ?? "", success_is: now?.success_is ?? "", numbers: now?.numbers ?? "plain", daily_limit: String(now?.daily_limit ?? 50), to: "",
  }))
  const [answers, setAnswers] = useState(!!now?.success_field)
  const [replace, setReplace] = useState(!now)
  const [more, setMore] = useState(false)
  const [tries, setTries] = useState<{ n: number; request?: string }>({ n: 0 }) // that failed
  const key = v.sign_in === "key"
  const kept = !replace && now?.sign_in === v.sign_in
  const summary = [v.format === "json" ? "JSON" : "Form", key && (v.key_in === "header" ? `key in the ${v.header || "…"} header` : "key inside the message"), `at most ${v.daily_limit || "…"} messages a day`].filter(Boolean).join(", ")
  return (
    <>
      <Heading title={now ? "Change SMS" : "Set up SMS"} text={now ? "The old details stay on until the new ones pass a test." : "Works with any provider that takes messages over the web. You need its guide for developers."} />
      {tries.n > 0 && <NotSaved key={tries.n} kept={!!now} />}
      {tries.request && <Request key={`request ${tries.n}`} text={tries.request} />}
      <Panel>
        <div className="p-5">
          <Form
            fields={[yours]}
            extraFields={shown}
            button="Send a test and save"
            cancel={cancelTo(now ? "/settings/sms" : "/settings")}
            extra={(problem, edited) => {
              const change = (to: Partial<typeof v>) => {
                edited()
                set((v) => ({ ...v, ...to }))
              }
              const field = (name: keyof typeof v & Name) => ({ name, value: v[name], problem: problem(name), onEdit: (value: string) => change({ [name]: value }), autoComplete: "off", autoCapitalize: "none", spellCheck: false })
              return (
                <>
                  <TextField {...field("url")} label="Address" inputMode="url" hint="Its guide calls this the endpoint or URL." autoFocus missing="Enter the address." />
                  <RadioRows label="How you sign in to it" value={v.sign_in} onPick={(sign_in) => change({ sign_in })} items={[{ value: "key", name: "With a key", hint: "Also called an API key or token" }, { value: "password", name: "With a username and password" }]} />
                  {!key && <TextField {...field("username")} label="Username" missing="Enter the username." />}
                  {kept ? (
                    <Kept label={key ? "Key" : "Password"} replace={() => setReplace(true)} />
                  ) : key ? (
                    <TextField {...field("key")} label="Key" type="password" autoComplete="new-password" hint="Kept encrypted on your server, and never shown again." missing="Enter the key." />
                  ) : (
                    <TextField {...field("password")} label="Password" type="password" autoComplete="new-password" hint="Kept encrypted on your server, and never shown again." missing="Enter the password." />
                  )}
                  <Rule />
                  <TextArea
                    name="body"
                    label="What to send"
                    rows={Math.min(14, Math.max(5, v.body.split("\n").length))}
                    value={v.body}
                    problem={problem("body")}
                    onEdit={(body) => change({ body })}
                    hint={
                      <>
                        Copy the example from the guide, then put <Mark>{"{to}"}</Mark>, <Mark>{"{text}"}</Mark> and <Mark>{"{sender}"}</Mark> where the number, message and sender name go.
                        {key && v.key_in === "body" && <> Put <Mark>{"{key}"}</Mark> where the key goes.</>}
                      </>
                    }
                  />
                  {v.body.includes("{sender}") && <TextField {...field("sender")} label="Sender name" maxLength={20} hint="The name your account may send as. Each business can have its own later." missing="Enter the sender name." />}
                  <More title="More options" text={more ? "For providers that do it another way" : summary} open={more} toggle={setMore}>
                    {key && (
                      <>
                        <RadioRows label="Where the key goes" value={v.key_in} onPick={(key_in) => change({ key_in })} items={[{ value: "header", name: "In a header", hint: "The usual place" }, { value: "body", name: "In the message itself", hint: "Put {key} in “What to send”" }]} />
                        {v.key_in === "header" && (
                          <Beside>
                            <TextField {...field("header")} required={false} label="Header" missing="" />
                            <TextField {...field("header_value")} required={false} label="What it says" missing="" />
                          </Beside>
                        )}
                        <Rule />
                      </>
                    )}
                    <RadioRows label="How it takes the message" value={v.format} onPick={(format) => change({ format })} items={[{ value: "json", name: "JSON", hint: "The usual one" }, { value: "form", name: "Form", hint: "Guides call it x-www-form-urlencoded" }]} />
                    <Rule />
                    <RadioRows
                      label="How it says the message was accepted"
                      value={answers ? "value" : "any"}
                      onPick={(how) => (edited(), setAnswers(how === "value"))}
                      items={[{ value: "any", name: "Any success code", hint: "Right for most providers" }, { value: "value", name: "A value in its answer", hint: "For providers that answer “OK” even when they refuse" }]}
                    />
                    {answers && (
                      <Beside>
                        <TextField {...field("success_field")} required={false} label="Name of the value" hint="Like status, or data.0.code" missing="" />
                        <TextField {...field("success_is")} required={false} label="Accepted when it is" hint="Like true. Commas between several." missing="" />
                      </Beside>
                    )}
                    <Rule />
                    <PickField label="How it writes numbers" value={v.numbers} onPick={(numbers) => change({ numbers: numbers as typeof v.numbers })} items={[{ value: "plain", label: "254712345678" }, { value: "plus", label: "+254712345678" }, { value: "local", label: "0712345678" }]} />
                    <TextField {...field("daily_limit")} required={false} label="Most messages in a day" inputMode="numeric" hint="So that a mistake can’t use up your credit." missing="" />
                  </More>
                  <Rule />
                  <TextField {...field("to")} {...testTo} />
                </>
              )
            }}
            send={async (proof) => {
              try {
                if (answers && !v.success_field.trim()) throw failed({ field: "success_field", message: "Enter the name of the value." })
                const got = await ask("post", "/api/settings/sms", { ...v, daily_limit: Number(v.daily_limit) || 0, ...(answers ? {} : { success_field: "", success_is: "" }), ...proof })
                if (!got.ok) {
                  setTries(({ n }) => ({ n: n + 1, request: got.request }))
                  throw failed(whyNoSMS(got, v))
                }
              } catch (error) {
                // The field has to be there before the form can point at it.
                if (error instanceof Refusal && error.field) {
                  const { field } = error
                  flushSync(() => {
                    if (field === "key" || field === "password") setReplace(true)
                    if (options.includes(field)) setMore(true)
                    if (field === "success_field") setAnswers(true)
                  })
                }
                throw error
              }
              await changedMessages()
              await go({ to: "/settings/sms", state: { said: `Your provider accepted the test to ${v.to.trim()}.` }, replace: true })
            }}
          />
        </div>
      </Panel>
      <p className="px-1 text-[13px] text-muted">It’s saved only if your provider accepts the test.</p>
    </>
  )
}

export function TestSMS() {
  const go = useNavigate()
  const [business, setBusiness] = useState("")
  const [request, setRequest] = useState("")
  return (
    <ForMessages up={up} name="SMS">
      {({ sms, senders }) => {
        if (!sms) return <Title>SMS is not set up</Title>
        const named = sms.body.includes("{sender}") && senders.length > 0
        return (
          <>
            <Heading title="Send a test SMS" text="It says “This is a test from PesaCast.”" />
            {request && <Request key={request} text={request} />}
            <Panel>
              <div className="p-5">
                <Form
                  fields={[testTo]}
                  extra={() => named && <PickField label="Send as" value={business || senders[0]!.id} onPick={setBusiness} items={senders.map((b) => ({ value: b.id, label: `${b.name} (${b.sender || sms.sender})` }))} />}
                  button="Send"
                  cancel={cancelTo("/settings/sms")}
                  send={async ({ to }) => {
                    setRequest("")
                    const got = await ask("post", "/api/settings/sms/test", { to, ...(named ? { business: business || senders[0]!.id } : {}) }).finally(changedMessages)
                    if (!got.ok) {
                      setRequest(got.request ?? "")
                      const why = whyNoSMS(got, sms)
                      throw failed(why.field === "to" ? why : { message: why.message })
                    }
                    await go({ to: "/settings/sms", state: { said: `Your provider accepted the test to ${to.trim()}.` }, replace: true })
                  }}
                />
              </div>
            </Panel>
          </>
        )
      }}
    </ForMessages>
  )
}

export function SMSLimit() {
  const go = useNavigate()
  return (
    <ForMessages up={up} name="SMS">
      {({ sms }) =>
        sms ? (
          <>
            <Heading title="Daily limit" text="So that a mistake can’t use up your credit." />
            <Panel>
              <div className="p-5">
                <Form
                  fields={[{ name: "daily_limit", label: "Most messages in a day", hint: `${many(sms.sent_today)} sent today`, inputMode: "numeric", autoComplete: "off", defaultValue: String(sms.daily_limit), missing: "Enter how many." }]}
                  button="Save"
                  cancel={cancelTo("/settings/sms")}
                  send={async (form) => {
                    await ask("post", "/api/settings/sms/limit", { daily_limit: Number(form.daily_limit) || 0 })
                    await changedMessages()
                    await go({ to: "/settings/sms", state: { said: "Limit saved." }, replace: true })
                  }}
                />
              </div>
            </Panel>
          </>
        ) : (
          <Title>SMS is not set up</Title>
        )
      }
    </ForMessages>
  )
}

export function ChangeSender() {
  const go = useNavigate()
  const { business = "" } = useParams({ strict: false })
  return (
    <ForMessages up={up} name="SMS">
      {({ sms, senders }) => {
        const b = senders.find((s) => s.id === business)
        if (!sms || !b) return <Title>This business is not here</Title>
        return (
          <>
            <Heading title={`Sender name of ${b.name}`} text="Who its SMS come from. Your provider has to allow the name first." />
            <Panel>
              <div className="p-5">
                <Form
                  fields={[{ name: "sender", label: "Sender name", hint: `Leave it empty to use ${sms.sender}, like the server.`, required: false, autoComplete: "off", spellCheck: false, maxLength: 20, defaultValue: b.sender, missing: "" }]}
                  button="Save"
                  cancel={cancelTo("/settings/sms")}
                  send={async (form) => {
                    await ask("post", "/api/businesses/{business}/sms-sender", form, { in: { business } })
                    await changedMessages()
                    await go({ to: "/settings/sms", state: { said: `Sender name of ${b.name} saved.` }, replace: true })
                  }}
                />
              </div>
            </Panel>
          </>
        )
      }}
    </ForMessages>
  )
}

export function TurnSMSOff() {
  const go = useNavigate()
  return (
    <ForMessages up={up} name="SMS">
      {({ sms }) => (
        <>
          <Heading title="Turn off SMS?" />
          <Lines>
            <li><Line icon={<Stop />} title="PesaCast sends no more SMS" /></li>
            <li><Line icon={<Bin />} title={`The details and ${sms?.sign_in ?? "key"} are deleted`} text="To turn it on again, you fill them in again. Sender names of businesses stay." /></li>
          </Lines>
          <div className="flex flex-wrap gap-2.5 *:w-auto">
            <Act look="danger" act={async () => {
              await ask("delete", "/api/settings/sms")
              await go({ to: "/settings", state: { said: "SMS is off." }, replace: true })
              await changedMessages()
            }}>
              Turn off SMS
            </Act>
            <ButtonLink look="raised">{cancelTo("/settings/sms")}</ButtonLink>
          </div>
        </>
      )}
    </ForMessages>
  )
}
