import { useQuery } from "@tanstack/react-query"
import { Link, useLocation } from "@tanstack/react-router"
import { ask, Refusal } from "../api"
import { Form } from "../components/form"
import { Card } from "../components/page"
import { ButtonLink } from "../components/ui/button"
import { role } from "../roles"
import { enter } from "../session"
import { CannotReach, Waiting } from "./states"

const names = new Intl.ListFormat("en")

/** Where an invite leads. */
export function Join() {
  const code = useLocation({ select: (l) => l.hash })
  const link = useQuery({ queryKey: ["join", code], queryFn: () => ask("post", "/api/join/check", { code }), staleTime: Infinity })
  if (link.isPending) return <Waiting />
  if (link.error) {
    if (!(link.error instanceof Refusal && link.error.code === "link_ended")) return <CannotReach error={link.error} again={() => void link.refetch()} />
    return (
      <Card title="This link no longer works" text="Each link works once, within 24 hours.">
        <p className="text-center">Ask the person who sent it for a new one.</p>
        <ButtonLink>
          <Link to="/sign-in">Go to sign in</Link>
        </ButtonLink>
      </Card>
    )
  }
  const { name, businesses } = link.data
  const several = businesses.length > 1
  return (
    <Card title={`Join ${businesses.length === 1 ? businesses[0] : "PesaCast"}`} text={`${several ? `For ${names.format(businesses)}. ` : ""}${role(link.data.role).joins}`}>
      <Form
        fields={[
          { name: "name", label: "Name", autoComplete: "name", maxLength: 80, defaultValue: name, missing: "Enter your name." },
          { name: "email", label: "Email", type: "email", autoComplete: "username", missing: "Enter your email." },
          { name: "password", label: "Password", type: "password", autoComplete: "new-password", hint: "At least 12 characters", missing: "Choose a password." },
        ]}
        button="Create account"
        send={async (account) => {
          await ask("post", "/api/join", { code, ...account })
          await enter()
          window.location.replace("/") // also takes the code out of the address
        }}
      />
    </Card>
  )
}
