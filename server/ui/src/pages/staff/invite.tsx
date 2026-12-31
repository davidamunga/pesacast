import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useState } from "react"
import { ask, type Business, type MadeLink } from "../../api"
import { Form } from "../../components/form"
import { Heading, Panel, Up } from "../../components/frame"
import { numbers } from "../../payments"
import { role } from "../../roles"
import { messages, people, queries, settings } from "../../session"
import { AccessFields, given, useAccess } from "./access"
import { Emailed, PassOn } from "./link"
import { password } from "./person"

export function Invite({ all }: { all: Business[] }) {
  const [access, setAccess] = useAccess(all)
  const [made, setMade] = useState<{ to: string; link: MadeLink }>()
  // The email needs the server's own address for the link.
  const email = useQuery(messages).data?.email
  const address = useQuery(settings).data?.address
  const emails = !!email && !email.paused && !!address
  const [to, setTo] = useState("")
  // The form has loaded the numbers that can be chosen.
  const names = given(access).businesses.flatMap((s) => [
    all.find((b) => b.id === s.id)?.name,
    ...(s.every_number ? [] : (queries.getQueryData(numbers(s.id).queryKey) ?? []).filter((n) => s.numbers.includes(n.id)).map((n) => n.name)),
  ])
  const gives = [role(access.role).name, ...names].join(", ")
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/settings/staff">Staff</Link>
      </Up>
      {made ? (
        made.link.emailed?.ok ? <Emailed {...made} email={to} gives={gives} /> : <PassOn {...made} gives={gives} />
      ) : (
        <>
          <Heading title="Invite someone" text={emails ? "They choose their own password." : "You get a link to send them. They choose their own password."} />
          <Panel>
            <div className="p-5">
              <Form
                fields={[{ name: "name", label: "Name", hint: "So you know who the link is for. They can change it.", autoComplete: "off", maxLength: 80, missing: "Enter a name." }, ...(emails ? [{ name: "email" as const, label: "Email (optional)", hint: "We send the link here. Leave it empty to pass the link on yourself.", type: "email", required: false, autoComplete: "off", autoCapitalize: "none", spellCheck: false, missing: "", onType: setTo }] : []), password]}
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
                button={emails && to.trim() ? "Send invite" : "Make link"}
                cancel={<Link to="/settings/staff">Cancel</Link>}
                send={async (form) => {
                  const link = await ask("post", "/api/invites", { ...form, ...given(access) })
                  setMade({ to: form.name.trim(), link })
                  await queries.invalidateQueries(people)
                }}
              />
            </div>
          </Panel>
        </>
      )}
    </main>
  )
}
