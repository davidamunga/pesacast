import { useQuery } from "@tanstack/react-query"
import { Link, useLocation, useNavigate, useParams } from "@tanstack/react-router"
import { useState, type ReactElement, type ReactNode } from "react"
import { encode } from "uqr"
import { ask } from "../api"
import { Act } from "../components/act"
import { CopyButton } from "../components/copy"
import { Form } from "../components/form"
import { Heading, Line, Lines, Panel, Part, Up, Warn } from "../components/frame"
import { Again, KeyIcon, Phone, Save, Shield } from "../components/icons"
import { Card } from "../components/page"
import { Button, ButtonLink } from "../components/ui/button"
import { CheckRow } from "../components/ui/checkbox"
import { dayName, inSentence } from "../format"
import { makePasskey, passkeysWork } from "../passkeys"
import { leave, queries, session, signInWith, usedRecoveryCode } from "../session"
import { Trouble } from "./states"

// What you sign in with besides your password: two-step sign-in, and passkeys.

const yours = { name: "current" as const, label: "Your password", type: "password", autoComplete: "current-password", missing: "Enter your password." }

const refresh = () => Promise.all([queries.invalidateQueries(signInWith), queries.invalidateQueries(session)])

function useDone() {
  const go = useNavigate()
  return async (said: string) => {
    await refresh()
    await go({ to: "/account", state: { said }, replace: true })
  }
}

/** Without more than a password, there may be nothing else to go back to yet. */
function useAccount() {
  const { data } = useQuery(session)
  return <Link to="/account">{data?.must_set_up ? "Back" : "Your account"}</Link>
}

const twoStep = <Link to="/account/two-step">Two-step sign-in</Link>

function Page({ up, title, text, children }: { up?: ReactElement<{ className?: string }>; title: string; text?: ReactNode; children: ReactNode }) {
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      {up && <Up>{up}</Up>}
      <Heading title={title} text={text} />
      {children}
    </main>
  )
}

const Inset = ({ children }: { children: ReactNode }) => (
  <Panel>
    <div className="grid gap-5 p-5">{children}</div>
  </Panel>
)

/** The two parts of your account that are about it. */
export function SigningIn({ password }: { password: ReactNode }) {
  const now = useQuery(signInWith)
  const you = useQuery(session)
  const { two_step, passkeys = [] } = now.data ?? {}
  const works = passkeysWork(you.data?.passkeys_at)
  return (
    <>
      <Part title="Signing in">
        <Lines>
          <li>{password}</li>
          <li>
            <Line
              icon={<Shield />}
              warn={two_step && two_step.codes_left < 3}
              title="Two-step sign-in"
              text={two_step ? `On · ${left(two_step.codes_left)}` : "Off. Also ask for a code from your phone"}
            >
              {now.data && (
                <ButtonLink size="small">
                  <Link to={two_step ? "/account/two-step" : "/account/two-step/new"}>
                    {two_step ? "Manage" : "Turn on"}
                    <span className="sr-only"> two-step sign-in</span>
                  </Link>
                </ButtonLink>
              )}
            </Line>
          </li>
        </Lines>
      </Part>
      <Part title="Passkeys">
        {now.data ? (
          <>
            <Lines label="Passkeys">
              {passkeys.map((k) => (
                <li key={k.id}>
                  <Line
                    icon={<KeyIcon />}
                    title={k.name}
                    text={k.works ? `Added ${inSentence(dayName(k.added_at))} · ${k.used_at ? `Used ${inSentence(dayName(k.used_at))}` : "Not used yet"}` : "Stopped working when the server’s address changed"}
                  >
                    <ButtonLink size="small">
                      <Link to="/account/passkeys/$passkey" params={{ passkey: k.id }}>
                        Remove<span className="sr-only"> the passkey from {k.name}</span>
                      </Link>
                    </ButtonLink>
                  </Line>
                </li>
              ))}
              {passkeys.length === 0 && (
                <li>
                  <Line icon={<KeyIcon />} title={works ? "No passkeys yet" : "Not available here"} text={works ? "Sign in with your fingerprint, face or screen lock" : <WhyNot at={you.data?.passkeys_at} />}>
                    {works && (
                      <ButtonLink size="small">
                        <Link to="/account/passkeys/new">Add<span className="sr-only"> a passkey</span></Link>
                      </ButtonLink>
                    )}
                  </Line>
                </li>
              )}
            </Lines>
            {passkeys.length > 0 &&
              (works ? (
                <div className="flex *:w-auto">
                  <ButtonLink look="raised">
                    <Link to="/account/passkeys/new">Add a passkey</Link>
                  </ButtonLink>
                </div>
              ) : (
                <p className="px-1 text-[13px] text-muted">
                  <WhyNot at={you.data?.passkeys_at} />
                </p>
              ))}
          </>
        ) : now.error ? (
          <Trouble error={now.error} again={() => void now.refetch()} />
        ) : (
          <div role="status" aria-label="Loading passkeys" className="wait bone h-[68px] rounded-2xl" />
        )}
      </Part>
    </>
  )
}

const left = (codes: number) => `${codes === 0 ? "no" : codes} recovery ${codes === 1 ? "code" : "codes"} left`

function WhyNot({ at }: { at?: string }) {
  if (!at) return "Passkeys need your server’s own web address, like https://pay.example.co.ke. An owner adds it in Settings."
  if (new URL(at).origin !== window.location.origin) return `Passkeys work only at ${at}. Open PesaCast there to use one.`
  return "This browser is too old for passkeys. Update it, or use two-step sign-in."
}

export function TwoStep() {
  const account = useAccount()
  const now = useQuery(signInWith)
  if (!now.data) return now.error ? <Trouble error={now.error} again={() => void now.refetch()} /> : null
  const on = now.data.two_step
  if (!on)
    return (
      <Page up={account} title="Two-step sign-in" text="It is off.">
        <div className="flex *:w-auto">
          <ButtonLink look="main">
            <Link to="/account/two-step/new">Turn on</Link>
          </ButtonLink>
        </div>
      </Page>
    )
  return (
    <Page up={account} title="Two-step sign-in" text={`On since ${inSentence(dayName(on.since))}`}>
      <Lines>
        <li>
          <Line icon={<Again />} warn={on.codes_left < 3} title="Recovery codes" text={`${on.codes_left} left. New ones replace these`}>
            <ButtonLink size="small">
              <Link to="/account/two-step/codes">Make new<span className="sr-only"> recovery codes</span></Link>
            </ButtonLink>
          </Line>
        </li>
        <li>
          <Line icon={<Phone />} title="Authenticator app" text="Move to a new phone or app">
            <ButtonLink size="small">
              <Link to="/account/two-step/new">Change<span className="sr-only"> the authenticator app</span></Link>
            </ButtonLink>
          </Line>
        </li>
        <li>
          <Line icon={<Shield />} title="Two-step sign-in" text="Go back to a password only">
            <ButtonLink size="small" look="dangerPlain">
              <Link to="/account/two-step/off">Turn off<span className="sr-only"> two-step sign-in</span></Link>
            </ButtonLink>
          </Line>
        </li>
      </Lines>
    </Page>
  )
}

/** Turns it on, or moves it to another app. */
export function SetUpTwoStep() {
  const account = useAccount()
  const now = useQuery(signInWith)
  const [start, setStart] = useState<{ secret: string; address: string; ticket: string }>()
  const [codes, setCodes] = useState<string[]>()
  if (codes) return <Codes codes={codes} title="Two-step sign-in is on" />
  const on = !!now.data?.two_step
  const cancel = <Link to={on ? "/account/two-step" : "/account"}>Cancel</Link>
  if (start)
    return (
      <Page up={account} title="Scan this with your phone" text="Use any authenticator app, such as Google Authenticator or 1Password.">
        <Inset>
          <Qr text={start.address} />
          <div className="flex items-center justify-between gap-4">
            <div className="min-w-0">
              <p className="text-[13px] text-muted">Can’t scan? Type this key in the app</p>
              <p className="font-mono text-sm font-medium select-all">{start.secret.replace(/(.{4})(?=.)/g, "$1 ")}</p>
            </div>
            <CopyButton what="key" text={start.secret} />
          </div>
          <Form
            key="code"
            fields={[{ name: "two_step", label: "6-digit code the app shows", inputMode: "numeric", autoComplete: "one-time-code", maxLength: 7, code: true, missing: "Enter the code that the app shows." }]}
            button={on ? "Use this app" : "Turn on"}
            cancel={cancel}
            send={async ({ two_step }) => {
              const made = await ask("post", "/api/account/two-step/finish", { ticket: start.ticket, two_step })
              queries.setQueryData(usedRecoveryCode.queryKey, false)
              setCodes(made.codes)
            }}
          />
        </Inset>
      </Page>
    )
  return (
    <Page
      up={on ? twoStep : account}
      title={on ? "Move to another app" : "Turn on two-step sign-in"}
      text={on ? "Your old app and recovery codes stop working once the new app is set up." : "You’ll enter a code from your phone each time you sign in. A stolen password is then not enough. Devices that used only your password are signed out."}
    >
      <Inset>
        <Form fields={[yours]} button="Continue" cancel={cancel} send={async (form) => setStart(await ask("post", "/api/account/two-step", form))} />
      </Inset>
    </Page>
  )
}

// Always black on white: many apps cannot read it the other way round.
function Qr({ text }: { text: string }) {
  const { size, data } = encode(text, { ecc: "M", border: 2 })
  const path = data.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join("")
  return (
    <svg role="img" aria-label="Code to scan with your authenticator app" width={216} height={216} viewBox={`0 0 ${size} ${size}`} shapeRendering="crispEdges" className="justify-self-center rounded-xl bg-white shadow-[0_0_0_1px_rgb(0_0_0/0.08)]">
      <path d={path} fill="#000" />
    </svg>
  )
}

export function NewCodes() {
  const [codes, setCodes] = useState<string[]>()
  if (codes) return <Codes codes={codes} title="These are your new codes" />
  return (
    <Page up={twoStep} title="Make new recovery codes" text="The ones you have stop working.">
      <Inset>
        <Form fields={[yours]} button="Make new codes" cancel={<Link to="/account/two-step">Cancel</Link>} send={async (form) => setCodes((await ask("post", "/api/account/two-step/codes", form)).codes)} />
      </Inset>
    </Page>
  )
}

function Codes({ codes, title }: { codes: string[]; title: string }) {
  const [saved, setSaved] = useState(false)
  const done = useDone()
  const file = `PesaCast recovery codes for ${window.location.host}\nEach works once, in place of a code from the app.\n\n${codes.join("\n")}\n`
  return (
    <Page title="Save your recovery codes" text={`${title}. If you lose your phone, one of these signs you in. Each works once.`}>
      <Inset>
        <ol aria-label="Recovery codes" className="grid grid-cols-2 gap-x-6 gap-y-2.5 font-mono font-medium select-all">
          {codes.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ol>
        <div className="flex items-center gap-5">
          <CopyButton what="recovery codes" text={codes.join("\n")} />
          <Button
            look="plain"
            size="small"
            onClick={() => {
              const link = document.createElement("a")
              link.href = URL.createObjectURL(new Blob([file], { type: "text/plain" }))
              link.download = "pesacast-recovery-codes.txt"
              link.click()
              setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
            }}
          >
            <Save />
            Download
          </Button>
        </div>
        <CheckRow label="I saved these somewhere safe" checked={saved} onChange={setSaved} />
      </Inset>
      <Warn>These are shown only now. Keep them away from the phone with the app.</Warn>
      <div className="flex *:w-auto *:min-w-24">
        <Button disabled={!saved} onClick={() => void done("Two-step sign-in is on, and you saved your recovery codes.")}>
          Done
        </Button>
      </div>
    </Page>
  )
}

export function TurnTwoStepOff() {
  const done = useDone()
  return (
    <Page up={twoStep} title="Turn off two-step sign-in?" text="Your password alone will then sign you in. Your recovery codes stop working.">
      <Inset>
        <Form
          fields={[yours]}
          button="Turn off"
          look="danger"
          cancel={<Link to="/account/two-step">Cancel</Link>}
          send={async (form) => {
            await ask("post", "/api/account/two-step/off", form)
            await done("Two-step sign-in is off.")
          }}
        />
      </Inset>
    </Page>
  )
}

export function AddPasskey() {
  const account = useAccount()
  const done = useDone()
  const you = useQuery(session)
  const at = you.data?.passkeys_at
  if (!passkeysWork(at))
    return (
      <Page up={account} title="Add a passkey" text={<WhyNot at={at} />}>
        {null}
      </Page>
    )
  return (
    <Page up={account} title="Add a passkey" text="Sign in with your fingerprint, face or screen lock instead of a password and code.">
      <Inset>
        <Form
          fields={[yours]}
          button="Continue"
          cancel={<Link to="/account">Cancel</Link>}
          send={async (form) => {
            await ask("post", "/api/account/passkeys/finish", await makePasskey(await ask("post", "/api/account/passkeys", form)))
            await done("Passkey added. Use it the next time you sign in.")
          }}
        />
      </Inset>
      <p className="px-1 text-[13px] text-muted">Your browser then asks where to keep it. A passkey works only at {at}. Devices that used only your password are signed out.</p>
    </Page>
  )
}

export function RemovePasskey() {
  const account = useAccount()
  const { passkey = "" } = useParams({ strict: false })
  const now = useQuery(signInWith)
  const done = useDone()
  const k = now.data?.passkeys.find((k) => k.id === passkey)
  if (!k) return now.data ? <Page up={account} title="This passkey is not here">{null}</Page> : now.error ? <Trouble error={now.error} again={() => void now.refetch()} /> : null
  return (
    <Page up={account} title="Remove this passkey?" text={`${k.name} can no longer sign you in with it. Delete it from that device too.`}>
      <Inset>
        <Form
          fields={[yours]}
          button="Remove"
          look="danger"
          cancel={<Link to="/account">Cancel</Link>}
          send={async (form) => {
            await ask("post", "/api/account/passkeys/{passkey}/remove", form, { in: { passkey } })
            await done("Passkey removed.")
          }}
        />
      </Inset>
    </Page>
  )
}

/** All that an owner or manager sees until they have more than a password, if an owner decided so. */
export function MustSetUp() {
  const you = useQuery(session)
  const works = passkeysWork(you.data?.passkeys_at)
  return (
    <Card title="One more thing" text="Owners and managers here need more than a password to sign in.">
      {works && (
        <div className="grid gap-1.5">
          <ButtonLink look="main">
            <Link to="/account/passkeys/new">
              <KeyIcon />
              Add a passkey
            </Link>
          </ButtonLink>
          <p className="text-[13px] text-muted">Your fingerprint, face or screen lock.</p>
        </div>
      )}
      <div className="grid gap-1.5">
        <ButtonLink look={works ? "raised" : "main"}>
          <Link to="/account/two-step/new">Use an authenticator app</Link>
        </ButtonLink>
        <p className="text-[13px] text-muted">A code from an app on your phone.</p>
      </div>
      <Act look="plain" act={leave}>
        Sign out
      </Act>
    </Card>
  )
}

/** After you signed in with a recovery code, on every page until you did something about it. */
export function Recovered() {
  const { data: used } = useQuery(usedRecoveryCode)
  const { data } = useQuery({ ...signInWith, enabled: used })
  const inAccount = useLocation({ select: (l) => l.pathname.startsWith("/account") })
  const n = data?.two_step?.codes_left
  if (!used || inAccount || n === undefined) return null
  return (
    <section aria-label="Recovery code used" className="grid gap-2.5">
      <Warn>You used a recovery code. {n === 0 ? "None are" : n === 1 ? "1 is" : `${n} are`} left. If you lost your phone, set up two-step sign-in on another.</Warn>
      <div className="flex flex-wrap gap-2.5 *:w-auto">
        <ButtonLink look="raised">
          <Link to="/account/two-step/new">Set up on another phone</Link>
        </ButtonLink>
        <Button look="raised" onClick={() => queries.setQueryData(usedRecoveryCode.queryKey, false)}>
          Not now
        </Button>
      </div>
    </section>
  )
}
