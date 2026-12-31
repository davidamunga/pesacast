import { Radio, RadioGroup, RadioIndicator } from "@ui-sdk/react/radio"
import { useId } from "react"

/** A few choices, each with a line about it. All of a choice can be pressed. */
export function RadioRows<V extends string>({ label, items, value, onPick }: { label: string; items: readonly { value: V; name: string; hint?: string }[]; value: V; onPick: (value: V) => void }) {
  const id = useId()
  return (
    <div>
      <p id={id} className="pb-1 text-sm font-medium">{label}</p>
      <RadioGroup aria-labelledby={id} value={value} onValueChange={(next) => next !== null && onPick(next as V)}>
        {items.map((item) => (
          <div key={item.value} className="relative flex min-h-11 items-start gap-3 py-2">
            <Radio
              id={`${id}-${item.value}`}
              value={item.value}
              aria-describedby={item.hint && `${id}-${item.value}-hint`}
              className="mt-px grid size-[22px] flex-none cursor-pointer place-items-center rounded-full border border-edge bg-card after:absolute after:inset-0 data-checked:border-transparent data-checked:bg-(--button-top)"
            >
              <RadioIndicator className="size-2 rounded-full bg-white" />
            </Radio>
            <div className="min-w-0">
              <label htmlFor={`${id}-${item.value}`} className="cursor-pointer font-medium">{item.name}</label>
              {item.hint && <p id={`${id}-${item.value}-hint`} className="text-[13px] text-muted">{item.hint}</p>}
            </div>
          </div>
        ))}
      </RadioGroup>
    </div>
  )
}
