import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ask, type Business, type Person, type Share } from "../../api"
import { Act } from "../../components/act"
import { Heading, Line, Lines, Part, Said, Up } from "../../components/frame"
import { Mail, Next, Phone, Plus } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { count, inSentence, until } from "../../format"
import { role } from "../../roles"
import { people, queries } from "../../session"
import { Trouble } from "../states"
import { SaferSignIn } from "./rule"

export const where = (businesses: Share[]) => {
  const [one, ...more] = businesses
  if (!one) return "No businesses"
  if (more.length) return count(businesses.length, "business").replace(/businesss$/, "businesses")
  return one.every_number ? one.name : `${one.name}, ${count(one.numbers.length, "number")}`
}

export function Staff({ person, all }: { person: Person; all: Business[] }) {
  const found = useQuery(people)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>
        <Link to="/settings">Settings</Link>
      </Up>
      <Said />
      {found.data && found.data.connect_again.length > 0 && (
        <Part title="Connect these phones again">
          <Lines label="Phones to connect again">
            {found.data.connect_again.map((n) => (
              <li key={n.id}>
                <Line icon={<Phone />} warn title={n.name} text={all.find((b) => b.id === n.business)?.name}>
                  <ButtonLink size="small">
                    <Link to="/b/$business/numbers/$number/phone" params={{ business: n.business, number: n.id }}>
                      Connect<span className="sr-only"> {n.name} again</span>
                    </Link>
                  </ButtonLink>
                </Line>
              </li>
            ))}
          </Lines>
          <p className="px-1 text-[13px] text-muted">Someone you removed knows their secret details. This stays here until each phone is connected again.</p>
        </Part>
      )}
      <Heading beside title="Staff" text="Who can sign in, and what they see.">
        <ButtonLink look="main" size="small">
          <Link to="/settings/staff/new">
            <Plus />
            Invite
          </Link>
        </ButtonLink>
      </Heading>
      {found.data ? (
        <>
          <Lines label="Staff">
            {found.data.people.map((p) => (
              <li key={p.id}>
                <Link to="/settings/staff/$person" params={{ person: p.id }} className="block -outline-offset-3 hover:bg-fill/50">
                  <Line initials={p.name} title={p.name} text={[role(p.role).name, p.id === person.id ? "You" : p.role !== "owner" && where(p.businesses)].filter(Boolean).join(" · ")}>
                    <span className="text-muted">
                      <Next />
                    </span>
                  </Line>
                </Link>
              </li>
            ))}
          </Lines>
          {found.data.invites.length > 0 && (
            <Part title="Waiting to join">
              <Lines label="Waiting to join">
                {found.data.invites.map((v) => (
                  <li key={v.id}>
                    <Line icon={<Mail />} title={v.name} text={`${role(v.role).name} · Link works until ${inSentence(until(v.ends_at))}`}>
                      <Act
                        look="plain"
                        size="small"
                        act={async () => {
                          await ask("delete", "/api/invites/{invite}", undefined, { in: { invite: v.id } })
                          await queries.invalidateQueries(people)
                        }}
                      >
                        End<span className="sr-only"> the invite for {v.name}</span>
                      </Act>
                    </Line>
                  </li>
                ))}
              </Lines>
              <p className="px-1 text-[13px] text-muted">Each link works once. Lost it? End the invite and make another.</p>
            </Part>
          )}
          <SaferSignIn all={found.data} />
        </>
      ) : found.error ? (
        <Trouble error={found.error} again={() => void found.refetch()} />
      ) : (
        <div role="status" aria-label="Loading staff" className="wait bone h-[204px] rounded-2xl" />
      )}
    </main>
  )
}
