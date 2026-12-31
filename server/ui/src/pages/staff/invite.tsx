import { Link } from "@tanstack/react-router"
import { useState } from "react"
import { ask, type Business, type MadeLink } from "../../api"
import { Form } from "../../components/form"
import { Heading, Panel, Up } from "../../components/frame"
import { numbers } from "../../payments"
import { role } from "../../roles"
import { people, queries } from "../../session"
import { AccessFields, given, useAccess } from "./access"
import { PassOn } from "./link"
import { password } from "./person"

export function Invite({ all }: { all: Business[] }) {
  const [access, setAccess] = useAccess(all)
  const [made, setMade] = useState<{ to: string; link: MadeLink }>()
  // The form has loaded the numbers that can be chosen.
  const names = given(access).businesses.flatMap((s) => [
    all.find((b) => b.id === s.id)?.name,
    ...(s.every_number ? [] : (queries.getQueryData(numbers(s.id).queryKey) ?? []).filter((n) => s.numbers.includes(n.id)).map((n) => n.name)),
  ])
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/settings/staff">Staff</Link>
      </Up>
      {made ? (
        <PassOn {...made} gives={[role(access.role).name, ...names].join(", ")} />
      ) : (
        <>
          <Heading title="Invite someone" text="You get a link to send them. They choose their own password." />
          <Panel>
            <div className="p-5">
              <Form
                fields={[{ name: "name", label: "Name", hint: "So you know who the link is for. They can change it.", autoComplete: "off", maxLength: 80, missing: "Enter a name." }, password]}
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
                button="Make link"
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
