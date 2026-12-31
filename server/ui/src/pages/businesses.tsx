import { Link, useNavigate } from "@tanstack/react-router"
import { ask, type Business, type Person } from "../api"
import { Form } from "../components/form"
import { Heading, Line, Lines, Logo, Panel, Said, Up } from "../components/frame"
import { Next, Pencil, Plus, Shop } from "../components/icons"
import { ButtonLink } from "../components/ui/button"
import { Both } from "../components/both"
import { count } from "../format"
import { isOwner, seesFigures } from "../roles"
import { businesses, queries } from "../session"

export function Businesses({ person, all }: { person: Person; all: Business[] }) {
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Said />
      <Heading title="Businesses" text={seesFigures(person) ? "Received today, in KES." : undefined}>
        {isOwner(person) && (
          <ButtonLink look="main" size="small">
            <Link to="/businesses/new">
              <Plus />
              Add business
            </Link>
          </ButtonLink>
        )}
      </Heading>
      <Lines label="Businesses">
        {all.map((b) => (
          <li key={b.id} className="flex items-center">
            <Link to="/b/$business" params={{ business: b.id }} className="min-w-0 flex-1 -outline-offset-3 hover:bg-fill/50">
              <Line wide icon={b.logo ? <Logo of={b} size={40} /> : <Shop />} title={b.name} text={b.numbers ? count(b.numbers, "number") : "No numbers yet"}>
                <span className="ml-auto flex flex-none items-center gap-3">
                  {b.received !== undefined && <Both till={b.till ?? 0} mpesa={b.received} named={all.some((one) => one.till)} />}
                  <span className="text-muted">
                    <Next />
                  </span>
                </span>
              </Line>
            </Link>
            {b.manage && (
              <Link to="/b/$business/rename" params={{ business: b.id }} aria-label={`Rename ${b.name}`} className="grid min-h-[68px] w-14 flex-none place-items-center self-stretch border-l border-line text-muted -outline-offset-3 hover:text-ink">
                <Pencil />
              </Link>
            )}
          </li>
        ))}
      </Lines>
    </main>
  )
}

const name = { name: "name" as const, label: "Business name", autoComplete: "off", maxLength: 80, missing: "Enter a name." }

export function AddBusiness() {
  const go = useNavigate()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/businesses">Businesses</Link>
      </Up>
      <Heading title="Add a business" text="It has its own numbers and payments." />
      <Panel>
        <div className="p-5">
          <Form
            fields={[name]}
            button="Add business"
            cancel={<Link to="/businesses">Cancel</Link>}
            send={async (form) => {
              const { id } = await ask("post", "/api/businesses", form)
              await queries.invalidateQueries(businesses)
              await go({ to: "/b/$business", params: { business: id }, replace: true })
            }}
          />
        </div>
      </Panel>
    </main>
  )
}

export function RenameBusiness({ business }: { business: Business }) {
  const go = useNavigate()
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/businesses">Businesses</Link>
      </Up>
      <Heading title={`Rename ${business.name}`} />
      <Panel>
        <div className="p-5">
          <Form
            fields={[{ ...name, defaultValue: business.name }]}
            button="Save"
            cancel={<Link to="/businesses">Cancel</Link>}
            send={async (form) => {
              await ask("patch", "/api/businesses/{business}", form, { in: { business: business.id } })
              await go({ to: "/businesses", replace: true })
              await queries.invalidateQueries(businesses)
            }}
          />
        </div>
      </Panel>
      <p className="px-1">
        <Link to="/b/$business/look" params={{ business: business.id }} className="font-medium text-accent underline underline-offset-2">Change its logo and color</Link>
      </p>
    </main>
  )
}
