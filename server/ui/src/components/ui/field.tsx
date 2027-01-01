import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { useId, useState, type ComponentProps, type ReactNode, type Ref } from "react"

type Props = Omit<ComponentProps<typeof Input>, "className" | "name"> & {
  name: string
  label: string
  hint?: string
  /** What the server said about the value. It goes away when the value changes. */
  problem?: string
  onEdit?: (value: string) => void
  /** For a code, which is read one character at a time. */
  code?: boolean
  /** Shown if it is left empty. */
  missing: string
  /** Stands in the field, before what is typed. */
  before?: string
}

const bad = "text-[13px] text-bad"

export function TextField({ name, label, hint, problem, onEdit, code, missing, type, before, ...input }: Props) {
  const secret = type === "password"
  const [shown, setShown] = useState(false)
  return (
    <Field name={name} invalid={problem ? true : undefined} className="group grid gap-1.5">
      <FieldLabel className="text-sm font-medium">{label}</FieldLabel>
      <div className="relative">
        {before && <span aria-hidden className="pointer-events-none absolute inset-y-0 left-3.5 grid place-items-center text-muted">{before}</span>}
        <Input
          required
          {...input}
          type={secret && shown ? "text" : type}
          onValueChange={(value) => onEdit?.(value)}
          className={`w-full rounded-[10px] border border-edge bg-card py-2 ${before ? "pl-[3.4rem]" : "pl-3.5"} ${code ? "min-h-14 font-mono text-2xl tracking-[0.18em]" : "min-h-[46px] text-base"} group-data-invalid:border-bad ${secret ? "pr-[4.5rem]" : "pr-3.5"}`}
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

/** For more than one line, like the body of a request, or `prose` for people. */
export function TextArea({ name, label, hint, problem, value, rows, prose, ref, onEdit, onCursor }: { name: string; label: string; hint: ReactNode; problem?: string; value: string; rows: number; prose?: boolean; ref?: Ref<HTMLTextAreaElement>; onEdit: (value: string) => void; onCursor?: (at: number) => void }) {
  const id = useId()
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-sm font-medium">{label}</label>
      <textarea
        ref={ref}
        id={id}
        name={name}
        rows={rows}
        value={value}
        spellCheck={!!prose}
        autoCapitalize={prose ? "sentences" : "none"}
        autoComplete="off"
        aria-invalid={!!problem}
        aria-describedby={`${id}-more`}
        onChange={(e) => onEdit(e.target.value)}
        onSelect={(e) => onCursor?.(e.currentTarget.selectionStart)}
        className={`w-full resize-y rounded-[10px] border border-edge bg-card px-3.5 text-base aria-invalid:border-bad ${prose ? "py-2" : "py-3 font-mono leading-relaxed sm:text-sm"}`}
      />
      <p id={`${id}-more`} data-slot={problem && "field-error"} className={problem ? bad : "text-[13px] text-muted"}>{problem ?? hint}</p>
    </div>
  )
}
