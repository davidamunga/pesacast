import { useQuery } from "@tanstack/react-query"
import { Link, useLocation } from "@tanstack/react-router"
import { useState } from "react"
import { ask, Refusal } from "../api"
import { Form } from "../components/form"
import { Card, OnServer } from "../components/page"
import { ButtonLink } from "../components/ui/button"
import { CheckRow } from "../components/ui/checkbox"
import { enter } from "../session"
import { CannotReach, Waiting } from "./states"

export function SignIn() {
  const [shared, setShared] = useState(false)
  return (
    <Card title="Sign in to PesaCast">
      <Form
        fields={[
          { name: "email", label: "Email", type: "email", autoComplete: "username", missing: "Enter your email." },
          { name: "password", label: "Password", type: "password", autoComplete: "current-password", missing: "Enter your password." },
        ]}
        extra={() => <CheckRow label="This is a shared device" hint="Signs you out after 12 hours" checked={shared} onChange={setShared} />}
        button="Sign in"
        send={async (form) => {
          await ask("post", "/api/session", { ...form, shared })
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

export function CantSignIn() {
  return (
    <Card title="Can’t sign in?" text="You need a link that sets a new password.">
      <p>Ask an owner to make one for you, in Settings, under Staff.</p>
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
  if (link.isPending) return <Waiting />
  if (link.error) {
    if (link.error instanceof Refusal && link.error.code === "link_ended") return <Expired />
    return <CannotReach error={link.error} again={() => void link.refetch()} />
  }
  const { email } = link.data
  return (
    <Card title="Set a new password" text={`For ${email}`}>
      <Form
        fields={[{ name: "password", label: "New password", type: "password", autoComplete: "new-password", hint: "At least 12 characters", missing: "Choose a password." }]}
        button="Save and sign in"
        send={async ({ password }) => {
          await ask("post", "/api/reset", { code, password })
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
