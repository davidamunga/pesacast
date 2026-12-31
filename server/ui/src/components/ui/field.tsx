import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { useState, type ComponentProps } from "react"

type Props = Omit<ComponentProps<typeof Input>, "className" | "name"> & {
  name: string
  label: string
  hint?: string
  /** What the server said about the value. It goes away when the value changes. */
  problem?: string
  onEdit?: () => void
  /** For a code, which is read one character at a time. */
  code?: boolean
  /** Shown if it is left empty. */
  missing: string
}

const bad = "text-[13px] text-bad"

export function TextField({ name, label, hint, problem, onEdit, code, missing, type, ...input }: Props) {
  const secret = type === "password"
  const [shown, setShown] = useState(false)
  return (
    <Field name={name} invalid={problem ? true : undefined} className="group grid gap-1.5">
      <FieldLabel className="text-sm font-medium">{label}</FieldLabel>
      <div className="relative">
        <Input
          required
          {...input}
          type={secret && shown ? "text" : type}
          onValueChange={onEdit}
          className={`w-full rounded-[10px] border border-edge bg-card py-2 pl-3.5 ${code ? "min-h-14 font-mono text-2xl tracking-[0.18em]" : "min-h-[46px] text-base"} group-data-invalid:border-bad ${secret ? "pr-[4.5rem]" : "pr-3.5"}`}
        />
        {secret && (
          <button
            type="button"
            aria-pressed={shown}
            aria-label={`Show ${label.toLowerCase()}`}
            onClick={() => setShown(!shown)}
            className="absolute inset-y-0 right-0 min-w-16 cursor-pointer rounded-[10px] text-sm font-medium text-muted hover:text-ink"
          >
            {shown ? "Hide" : "Show"}
          </button>
        )}
      </div>
      {hint && <FieldDescription className="text-[13px] text-muted group-data-invalid:hidden">{hint}</FieldDescription>}
      <FieldError match="valueMissing" className={bad}>{missing}</FieldError>
      <FieldError match="typeMismatch" className={bad}>Enter an email address, like jane@example.com.</FieldError>
      {problem && <FieldError match className={bad}>{problem}</FieldError>}
    </Field>
  )
}
