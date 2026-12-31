import { Fragment, useRef, useState, type ReactElement, type ReactNode } from "react"
import { Refusal, type Refused } from "../api"
import { Button, ButtonLink } from "./ui/button"
import { TextField } from "./ui/field"
import type { ComponentProps } from "react"

type Name = NonNullable<Refused["field"]> | "code"
type Row = Omit<ComponentProps<typeof TextField>, "name" | "problem" | "onEdit"> & { name: Name }

/** A form that sends once, and shows what the server says next to the field it is about. */
export function Form<N extends Name>({ fields, button, cancel, send, extra, children }: { fields: (Row & { name: N })[]; button: string; cancel?: ReactElement<{ className?: string }>; send: (values: Record<N, string>) => Promise<unknown>; /** Other choices. They come before your current password, or last. */ extra?: (problem: (field: Name) => string | undefined, edited: () => void) => ReactNode; children?: ReactNode }) {
  const [problem, setProblem] = useState<Refusal>()
  const form = useRef<HTMLFormElement>(null)
  const finished = useRef<() => void>(undefined)

  async function submit() {
    const data = new FormData(form.current!)
    try {
      setProblem(undefined)
      await send(Object.fromEntries(fields.map((f) => [f.name, String(data.get(f.name) ?? "")])) as Record<N, string>)
    } catch (error) {
      const no = error instanceof Refusal ? error : new Refusal("failed", "Something went wrong. Try again.")
      setProblem(no)
      const about = fields.find((f) => f.name === no.field) ?? (no.code === "wrong_password" ? fields.find((f) => f.name === "password") : undefined)
      const input = about && form.current?.elements.namedItem(about.name)
      if (input instanceof HTMLInputElement) input.focus()
    } finally {
      finished.current?.()
    }
  }

  const about = (field: Name) => (problem?.field === field ? problem.message : undefined)
  const inField = fields.some((f) => f.name === problem?.field) || (!!extra && (problem?.field === "numbers" || problem?.field === "businesses"))
  return (
    <form
      ref={form}
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        void submit()
      }}
    >
      {fields.map((f, i) => (
        <Fragment key={f.name}>
          {f.name === "current" && extra?.(about, () => setProblem(undefined))}
          <TextField autoFocus={i === 0} {...f} problem={about(f.name)} onEdit={() => setProblem(undefined)} />
        </Fragment>
      ))}
      {!fields.some((f) => f.name === "current") && extra?.(about, () => setProblem(undefined))}
      {/* Always there, so that a screen reader notices when it fills. */}
      <p role="alert" className="text-sm text-bad empty:hidden">
        {problem && !inField ? problem.message : null}
      </p>
      {/* The press comes before the submit event. The button waits for the promise and ignores more presses. */}
      <div className={cancel && "flex flex-wrap gap-2.5 *:w-auto *:min-w-24"}>
      <Button type="submit" pendingAnnouncement="One moment" onClick={() => (form.current?.matches(":valid") ? new Promise<void>((done) => (finished.current = done)) : undefined)}>
        {button}
      </Button>
      {cancel && <ButtonLink>{cancel}</ButtonLink>}
      </div>
      {children}
    </form>
  )
}
