import { Link } from "@tanstack/react-router"
import { useId, useRef, useState } from "react"
import { ask, type Business, type Person } from "../api"
import { accentStyle, colors } from "../color"
import { Act } from "../components/act"
import { Heading, Logo, Panel, Part, Up } from "../components/frame"
import { Button } from "../components/ui/button"
import { smallPicture } from "../picture"
import { isOwner } from "../roles"
import { businesses, queries } from "../session"

/** The logo and color of a business. */
export function Look({ person, business }: { person: Person; business: Business }) {
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>
        {isOwner(person) ? <Link to="/settings">Settings</Link> : <Link to="/businesses">Businesses</Link>}
      </Up>
      <Heading title={`Logo and color of ${business.name}`} text="Everyone who opens this business sees them." />
      <Picture business={business} />
      <Color business={business} />
    </main>
  )
}

function Picture({ business }: { business: Business }) {
  const input = useRef<HTMLInputElement>(null)
  const [state, setState] = useState<{ said?: string; problem?: string; busy?: boolean }>({})
  const at = { in: { business: business.id } }

  async function choose(file: File) {
    setState({ busy: true })
    try {
      await ask("post", "/api/businesses/{business}/logo", { png: await smallPicture(file) }, at)
      await queries.invalidateQueries(businesses)
      setState({ said: "Logo saved." })
    } catch (error) {
      setState({ problem: error instanceof Error ? error.message : "Something went wrong. Try again." })
    }
  }

  return (
    <Part title="Logo">
      <Panel>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-4 p-5">
          <Logo of={business} size={72} />
          <div className="grid min-w-0 flex-1 gap-3">
            <p className="text-[13px] text-muted">A square PNG, JPEG or WebP works best.</p>
            <div className="flex flex-wrap items-center gap-2.5 *:w-auto">
              {/* The button is what people use. A file field cannot be made to look like the others. */}
              <input
                ref={input}
                type="file"
                accept="image/png,image/jpeg,image/webp"
                aria-label="Logo"
                hidden
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  e.target.value = "" // so that the same file can be chosen again
                  if (file) void choose(file)
                }}
              />
              <Button look="plain" size="small" type="button" disabled={state.busy} onClick={() => input.current?.click()}>
                {business.logo ? "Change logo" : "Choose logo"}
              </Button>
              {business.logo && (
                <Act
                  look="dangerPlain"
                  size="small"
                  act={async () => {
                    await ask("delete", "/api/businesses/{business}/logo", undefined, at)
                    await queries.invalidateQueries(businesses)
                    setState({ said: "Logo removed." })
                  }}
                >
                  Remove
                </Act>
              )}
            </div>
            <p role="status" className="font-medium text-green empty:hidden">{state.said}</p>
            <p role="alert" className="text-sm text-bad empty:hidden">{state.problem}</p>
          </div>
        </div>
      </Panel>
    </Part>
  )
}

function Color({ business }: { business: Business }) {
  const [color, setColor] = useState(business.color)
  const [saved, setSaved] = useState(false)
  const other = useId()
  const own = !colors.some(([c]) => c === color)
  const pick = (next: string) => {
    setSaved(false)
    setColor(next)
  }
  return (
    <Part title="Color">
      <Panel>
        <div className="grid gap-5 p-5">
          <fieldset className="grid gap-3">
            <legend className="mb-3 text-[13px] text-muted">For buttons and links. Money received stays green.</legend>
            <div className="flex flex-wrap gap-2.5">
              {colors.map(([value, name]) => (
                <label key={value} title={name} className="relative grid size-11 cursor-pointer place-items-center rounded-full border-2 border-transparent has-checked:border-ink has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent">
                  <input type="radio" name="color" value={value} checked={color === value} onChange={() => pick(value)} className="sr-only" />
                  <span aria-hidden className="size-8 rounded-full shadow-[0_0_0_1px_rgb(127_127_127/0.35)]" style={{ background: value || "#00852f" }} />
                  <span className="sr-only">{name}</span>
                </label>
              ))}
            </div>
            <div className="flex items-center gap-3">
              <input id={other} type="color" value={color || "#00852f"} onChange={(e) => pick(e.target.value)} className={`h-11 w-14 cursor-pointer rounded-[10px] border-2 bg-card p-1 ${own ? "border-ink" : "border-line"}`} />
              <label htmlFor={other} className="cursor-pointer font-medium">Another color</label>
            </div>
          </fieldset>
          <div style={accentStyle(color)} className="flex flex-wrap items-center gap-x-4 gap-y-3 *:w-auto">
            <Act
              act={async () => {
                await ask("post", "/api/businesses/{business}/color", { color }, { in: { business: business.id } })
                await queries.invalidateQueries(businesses)
                setSaved(true)
              }}
            >
              Save color
            </Act>
            <span className="font-medium text-accent underline underline-offset-2">Links look like this</span>
            <p role="status" className="font-medium text-green empty:hidden">{saved && "Color saved."}</p>
          </div>
        </div>
      </Panel>
    </Part>
  )
}
