import { useQuery } from "@tanstack/react-query"
import { Fragment, useRef, useState, type ReactElement, type ReactNode } from "react"
import { flushSync } from "react-dom"
import { ask, Refusal, type Refused } from "../api"
import { passkeysWork, askPasskey } from "../passkeys"
import { session } from "../session"
import { Act } from "./act"
import { KeyIcon } from "./icons"
import { Button, ButtonLink } from "./ui/button"
import { TextField } from "./ui/field"
import type { ComponentProps } from "react"

export type Name = NonNullable<Refused["field"]> | "code"
type Row = Omit<ComponentProps<typeof TextField>, "name" | "problem" | "onEdit"> & { name: Name; /** Told as it is typed. */ onType?: (value: string) => void }

/** A code from the app, for a form that also takes a recovery code. */
export const eitherCode = { name: "two_step" as const, label: "Code from the app", hint: "Or one of your recovery codes", autoComplete: "one-time-code", autoCapitalize: "characters", spellCheck: false, maxLength: 20, code: true, missing: "Enter the code from your authenticator app." }

export const Or = () => (
  <p className="flex items-center gap-3 text-[13px] text-muted before:h-px before:flex-1 before:bg-line after:h-px after:flex-1 after:bg-line">or</p>
)

/**
 * A form that sends once, and shows what the server says next to the field it is about. One that asks
 * for your current password also asks for a code if you have two-step sign-in, or takes a passkey in
 * place of both.
 */
export function Form<N extends Name>({ fields: given, button, look, cancel, send, extra, extraFields = ["numbers", "businesses"], children }: { fields: (Row & { name: N })[]; button: string; look?: ComponentProps<typeof Button>["look"]; cancel?: ReactElement<{ className?: string }>; send: (values: Record<N, string> & { two_step?: string }) => Promise<unknown>; /** Other choices. They come before your current password, or last. */ extra?: (problem: (field: Name) => string | undefined, edited: () => void) => ReactNode; /** What `extra` shows a problem of by itself. */ extraFields?: Name[]; children?: ReactNode }) {
  const [problem, setProblem] = useState<Refusal>()
  const form = useRef<HTMLFormElement>(null)
  const finished = useRef<() => void>(undefined)
  const asks = given.some((f) => f.name === "current")
  const { data: you } = useQuery({ ...session, enabled: asks })
  const [confirmed, setConfirmed] = useState(false) // with a passkey
  const fields: Row[] = given.flatMap((f) => (f.name !== "current" ? [f] : confirmed ? [] : you?.two_step ? [f, eitherCode] : [f]))
  const passkey = asks && !confirmed && you?.passkey && passkeysWork(you.passkeys_at)

  async function submit() {
    const data = new FormData(form.current!)
    try {
      setProblem(undefined)
      const values = fields.map((f) => [f.name, String(data.get(f.name) ?? "")])
      await send(Object.fromEntries(confirmed ? [...values, ["current", ""]] : values) as Record<N, string>)
    } catch (error) {
      const no = error instanceof Refusal ? error : new Refusal("failed", "Something went wrong. Try again.")
      setProblem(no)
      if (confirmed && no.field === "current") setConfirmed(false) // that was too long ago
      const about = fields.find((f) => f.name === no.field) ?? (no.code === "wrong_password" ? fields.find((f) => f.name === "password") : undefined)
      const input = form.current?.elements.namedItem(about?.name ?? no.field ?? "")
      if (input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement) input.focus()
    } finally {
      finished.current?.()
    }
  }

  async function confirm() {
    await ask("post", "/api/account/confirm/passkey/finish", await askPasskey(await ask("post", "/api/account/confirm/passkey")))
    flushSync(() => setConfirmed(true))
    const empty = [...form.current!.querySelectorAll("input")].find((i) => i.required && !i.value)
    if (empty) empty.focus()
    else form.current!.querySelector<HTMLButtonElement>("button[type=submit]")?.click()
  }

  const about = (field: Name) => (problem?.field === field ? problem.message : undefined)
  const inField = fields.some((f) => f.name === problem?.field) || (!!extra && !!problem?.field && extraFields.includes(problem.field))
  return (
    <form
      ref={form}
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        void submit()
      }}
    >
      {fields.map(({ onType, ...f }, i) => (
        <Fragment key={f.name}>
          {f.name === "current" && extra?.(about, () => setProblem(undefined))}
          {f.name === "current" && passkey && (
            <>
              <Act look="raised" act={confirm}>
                <KeyIcon />
                Confirm with a passkey
              </Act>
              <Or />
            </>
          )}
          <TextField autoFocus={i === 0 && !passkey} {...f} problem={about(f.name)} onEdit={(value) => (setProblem(undefined), onType?.(value))} />
        </Fragment>
      ))}
      {!fields.some((f) => f.name === "current") && extra?.(about, () => setProblem(undefined))}
      {confirmed && <p role="status" className="font-medium text-green">Confirmed with your passkey.</p>}
      {/* Always there, so that a screen reader notices when it fills. */}
      <p role="alert" className="text-sm text-bad empty:hidden">
        {problem && !inField ? problem.message : null}
      </p>
      {/* The press comes before the submit event. The button waits for the promise and ignores more presses. */}
      <div className={cancel && "flex flex-wrap gap-2.5 *:w-auto *:min-w-24"}>
      <Button type="submit" look={look} pendingAnnouncement="One moment" onClick={() => (form.current?.matches(":valid") ? new Promise<void>((done) => (finished.current = done)) : undefined)}>
        {button}
      </Button>
      {cancel && <ButtonLink>{cancel}</ButtonLink>}
      </div>
      {children}
    </form>
  )
}
