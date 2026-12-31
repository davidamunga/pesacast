import { useQuery } from "@tanstack/react-query"
import { Link, useLocation } from "@tanstack/react-router"
import { useState } from "react"
import { ask, Refusal } from "../api"
import { Act } from "../components/act"
import { eitherCode, Form, Or } from "../components/form"
import { KeyIcon } from "../components/icons"
import { Card, OnServer } from "../components/page"
import { Button, ButtonLink } from "../components/ui/button"
import { CheckRow } from "../components/ui/checkbox"
import { count } from "../format"
import { passkeysWork, askPasskey } from "../passkeys"
import { enter, isRecoveryCode, queries, session, usedRecoveryCode } from "../session"
import { CannotReach, Waiting } from "./states"

/** What was typed, while something else is still needed. */
type Typed = { email: string; password: string }

export function SignIn() {
  const [shared, setShared] = useState(false)
  const [next, setNext] = useState<{ need: "code" | "passkey"; typed: Typed }>()
  const { data } = useQuery(session)
  const passkeys = passkeysWork(data?.passkeys_at)
  const withPasskey = async () => {
    await ask("post", "/api/session/passkey/finish", { ...(await askPasskey(await ask("post", "/api/session/passkey"))), shared })
    await enter()
  }
  const back = () => setNext(undefined)
  if (next?.need === "code") return <Code typed={next.typed} shared={shared} back={back} />
  if (next)
    return (
      <Card title="Now use your passkey" text="Owners and managers here need more than a password to sign in.">
        {passkeys ? (
          <Act act={withPasskey}>
            <KeyIcon />
            Use your passkey
          </Act>
        ) : (
          <p>{data?.passkeys_at && new URL(data.passkeys_at).origin !== window.location.origin ? `Your passkey works only at ${data.passkeys_at}. Open PesaCast there.` : "This browser can’t use it. Try the device where you made it."}</p>
        )}
        <Button look="plain" onClick={back}>Back</Button>
        <Lost>Lost it?</Lost>
      </Card>
    )
  return (
    <Card title="Sign in to PesaCast">
      {passkeys && (
        <>
          <Act look="raised" act={withPasskey}>
            <KeyIcon />
            Sign in with a passkey
          </Act>
          <Or />
        </>
      )}
      <Form
        fields={[
          { name: "email", label: "Email", type: "email", autoComplete: "username", missing: "Enter your email." },
          { name: "password", label: "Password", type: "password", autoComplete: "current-password", missing: "Enter your password." },
        ]}
        extra={() => <CheckRow label="This is a shared device" hint={data?.state === "signed_out" && data.shared_hours ? `Signs you out after ${count(data.shared_hours, "hour")}` : undefined} checked={shared} onChange={setShared} />}
        button="Sign in"
        send={async (form) => {
          try {
            await ask("post", "/api/session", { ...form, shared })
          } catch (error) {
            const need = error instanceof Refusal && (error.code === "code_needed" ? "code" : error.code === "passkey_needed" ? "passkey" : undefined)
            if (!need) throw error
            return setNext({ need, typed: form })
          }
          await enter()
        }}
      >
        <Link to="/cant-sign-in" className="inline-flex min-h-11 items-center justify-self-center rounded-md px-1 font-medium underline underline-offset-3">
          Can’t sign in?
        </Link>
      </Form>
    </Card>
  )
}

const Lost = ({ children }: { children: string }) => (
  <p className="border-t border-line pt-4 text-center text-sm text-muted">{children} Ask an owner to reset how you sign in. <Link to="/cant-sign-in" className="font-medium text-ink underline underline-offset-3">You’re the only owner?</Link></p>
)

function Code({ typed, shared, back }: { typed: Typed; shared: boolean; back: () => void }) {
  const [recovery, setRecovery] = useState(false)
  return (
    <Card title={recovery ? "Use a recovery code" : "Enter your code"} text={recovery ? "One of the 10 codes you saved. Each works once." : "Open your authenticator app and type the 6-digit code for PesaCast."}>
      <Form
        key={String(recovery)}
        fields={[
          recovery
            ? { ...eitherCode, label: "Recovery code", hint: "Capitals and dashes don’t matter", autoComplete: "off", missing: "Enter one of your recovery codes." }
            : { ...eitherCode, label: "6-digit code", hint: undefined, inputMode: "numeric", maxLength: 7 },
        ]}
        button="Sign in"
        send={async ({ two_step }) => {
          await ask("post", "/api/session", { ...typed, two_step, shared })
          await enter()
          if (isRecoveryCode(two_step)) queries.setQueryData(usedRecoveryCode.queryKey, true)
        }}
      >
        <div className="grid justify-items-center">
          <button type="button" onClick={() => setRecovery(!recovery)} className={quiet}>
            {recovery ? "Use the app instead" : "Lost your phone? Use a recovery code"}
          </button>
          <button type="button" onClick={back} className={quiet}>
            Back
          </button>
        </div>
      </Form>
      {recovery && <Lost>No codes either?</Lost>}
    </Card>
  )
}

const quiet = "inline-flex min-h-11 cursor-pointer items-center rounded-md px-1 font-medium underline underline-offset-3"

export function CantSignIn() {
  return (
    <Card title="Can’t sign in?" text="You need a link that sets a new password.">
      <p>Ask an owner to make one for you, in Settings, under Staff. They can also reset two-step sign-in and passkeys there.</p>
      <p>If you are the only owner, run this on your server:</p>
      <OnServer>reset-owner</OnServer>
      <ButtonLink>
        <Link to="/sign-in">Back to sign in</Link>
      </ButtonLink>
    </Card>
  )
}

export function Reset() {
  const code = useLocation({ select: (l) => l.hash })
  const link = useQuery({ queryKey: ["reset", code], queryFn: () => ask("post", "/api/reset/check", { code }), staleTime: Infinity })
  const [saved, setSaved] = useState(false)
  if (saved)
    return (
      <Card title="New password saved" text="Now sign in with your passkey.">
        <ButtonLink look="main">
          <a href="/sign-in">Sign in</a>
        </ButtonLink>
      </Card>
    )
  if (link.isPending) return <Waiting />
  if (link.error) {
    if (link.error instanceof Refusal && link.error.code === "link_ended") return <Expired />
    return <CannotReach error={link.error} again={() => void link.refetch()} />
  }
  const { email, two_step } = link.data
  return (
    <Card title="Set a new password" text={`For ${email}`}>
      <Form
        fields={[{ name: "password", label: "New password", type: "password", autoComplete: "new-password", hint: "At least 12 characters", missing: "Choose a password." }, ...(two_step ? [eitherCode] : [])]}
        button="Save and sign in"
        send={async (form) => {
          const now = await ask("post", "/api/reset", { code, ...form })
          if (now.state === "signed_out") return setSaved(true)
          await enter()
          window.location.replace("/") // also takes the code out of the address
        }}
      >
        {/* So that a password manager saves the new password for the right account. */}
        <input type="text" autoComplete="username" value={email} readOnly hidden />
        <p className="text-center text-[13px] text-muted">This signs you out everywhere else.</p>
      </Form>
    </Card>
  )
}

function Expired() {
  return (
    <Card title="This link has expired" text="Each link works once, within 24 hours.">
      <p>Ask an owner for a new one. If you are the only owner, run this on your server:</p>
      <OnServer>reset-owner</OnServer>
      <ButtonLink>
        <Link to="/sign-in">Back to sign in</Link>
      </ButtonLink>
    </Card>
  )
}
