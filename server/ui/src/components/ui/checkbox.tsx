import { Checkbox, CheckboxIndicator } from "@ui-sdk/react/checkbox"
import { useId } from "react"
import { Check } from "../icons"

/** A choice with its words, all of which can be pressed. */
export function CheckRow({ label, hint, checked, onChange }: { label: string; hint?: string; checked: boolean; onChange: (checked: boolean) => void }) {
  const id = useId()
  return (
    <div className="relative flex min-h-11 items-start gap-3 py-2">
      <Checkbox
        id={id}
        checked={checked}
        onCheckedChange={(next) => onChange(next === true)}
        aria-describedby={hint && `${id}-hint`}
        className="mt-px grid size-[22px] flex-none cursor-pointer place-items-center rounded-md border border-edge bg-card text-white after:absolute after:inset-0 data-checked:border-transparent data-checked:bg-(--button-top)"
      >
        <CheckboxIndicator>
          <Check size={16} />
        </CheckboxIndicator>
      </Checkbox>
      <div className="min-w-0">
        <label htmlFor={id} className="cursor-pointer font-medium wrap-anywhere">{label}</label>
        {hint && <p id={`${id}-hint`} className="text-[13px] text-muted">{hint}</p>}
      </div>
    </div>
  )
}
