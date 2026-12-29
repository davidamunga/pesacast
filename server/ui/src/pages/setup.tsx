import { useQuery } from "@tanstack/react-query"
import { useLocation, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { ask, Refusal } from "../api"
import { Card, OnServer } from "../components/page"
import { Form } from "../components/form"
import { businesses, enter, queries } from "../session"
import { CannotReach, Waiting } from "./states"

export function Setup() {
  const fromLink = useLocation({ select: (l) => l.hash })
  const [code, setCode] = useState("")
  const link = useQuery({
    queryKey: ["setup", fromLink],
    queryFn: () => ask("post", "/api/setup/check", { code: fromLink }).then(() => true),
    enabled: fromLink !== "" && code === "",
    staleTime: Infinity,
  })
  if (code) return <Account code={code} />
  if (link.isLoading) return <Waiting />
  if (link.data) return <Account code={fromLink} />
  const ended = link.error instanceof Refusal && link.error.code === "link_ended"
  if (link.error && !ended) return <CannotReach error={link.error} again={() => void link.refetch()} />
  return (
    <Card title="Confirm it’s your server" text={ended ? "That link has expired. Enter the newest setup code." : "Enter the setup code shown when you started PesaCast."}>
      <Form
        fields={[{ name: "code", label: "Setup code", autoComplete: "off", autoCapitalize: "none", spellCheck: false, missing: "Enter the setup code." }]}
        button="Continue"
        send={async (typed) => {
          const code = typed.code.trim().replace(/^.*#/, "") // the whole link works too
          await ask("post", "/api/setup/check", { code })
          setCode(code)
        }}
      />
      <div className="grid gap-2 border-t border-line pt-4">
        <p className="text-[13px] text-muted">Lost the code? On your server, run:</p>
        <OnServer>setup-link</OnServer>
      </div>
    </Card>
  )
}

function Account({ code }: { code: string }) {
  return (
    <Card title="Welcome to PesaCast" text="Create your owner account.">
      <Form
        fields={[
          { name: "name", label: "Name", autoComplete: "name", maxLength: 80, missing: "Enter your name." },
          { name: "email", label: "Email", type: "email", autoComplete: "username", missing: "Enter your email." },
          { name: "password", label: "Password", type: "password", autoComplete: "new-password", hint: "At least 12 characters", missing: "Choose a password." },
        ]}
        button="Create account"
        send={async (account) => {
          await ask("post", "/api/setup", { code, ...account })
          await enter()
        }}
      />
    </Card>
  )
}

export function FirstBusiness() {
  const navigate = useNavigate()
  return (
    <Card title="Name your business" text="You can add more later.">
      <Form
        fields={[{ name: "name", label: "Business name", autoComplete: "organization", maxLength: 80, missing: "Enter a name." }]}
        button="Continue"
        send={async ({ name }) => {
          await ask("post", "/api/businesses", { name })
          await queries.fetchQuery({ ...businesses, staleTime: 0 })
          await navigate({ to: "/", replace: true })
        }}
      />
    </Card>
  )
}
