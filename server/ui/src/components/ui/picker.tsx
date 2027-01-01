import { Select, SelectContent, SelectItem, SelectItemIndicator, SelectTrigger, SelectValue } from "@ui-sdk/react/select"
import { useId } from "react"
import { Check, Choose } from "../icons"

const looks = {
  box: "max-w-full min-h-11 rounded-[10px] bg-card px-3 text-sm font-medium shadow-[0_0_0_1px_var(--ring)] hover:bg-fill",
  field: "w-full min-h-[46px] justify-between rounded-[10px] border border-edge aria-invalid:border-bad bg-card pr-3 pl-3.5 text-base",
  // As tall for a finger as the rest, without moving what is above it.
  title: "relative after:absolute after:-inset-y-[11px] after:inset-x-0 max-w-[calc(100%+0.75rem)] -mx-1.5 rounded-md px-1.5 text-base leading-snug font-semibold hover:bg-fill",
}

/** Picks one from a short list. */
export function Picker({ label, look = "box", problem, items, value, onPick }: { label: string; look?: keyof typeof looks; /** The id of what is wrong with it. */ problem?: string; items: { value: string; label: string }[]; value: string; onPick: (value: string) => void }) {
  return (
    <Select items={items} value={value} onValueChange={(next) => next !== null && onPick(next)}>
      <SelectTrigger aria-label={label} aria-invalid={problem ? true : undefined} aria-describedby={problem} className={`inline-flex min-w-0 cursor-pointer items-center gap-2 ${looks[look]}`}>
        <span className="truncate">
          <SelectValue />
        </span>
        <span className="text-muted">
          <Choose />
        </span>
      </SelectTrigger>
      <SelectContent className="z-10 max-h-80 max-w-[calc(100vw-2rem)] min-w-48 overflow-auto rounded-[14px] bg-card p-1.5 shadow-card outline-none">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value} className="flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-[9px] px-3 text-[15px] data-highlighted:bg-fill">
            <span className="min-w-0 wrap-anywhere">{item.label}</span>
            <SelectItemIndicator className="text-accent">
              <Check />
            </SelectItemIndicator>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

/** The same in a form, with its name above it. */
export function PickField({ label, hint, problem, ...picker }: Omit<Parameters<typeof Picker>[0], "look"> & { hint?: string }) {
  const id = useId()
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] content-start gap-1.5">
      <p aria-hidden className="text-sm font-medium">{label}</p>
      <Picker {...picker} label={label} look="field" problem={problem && id} />
      {problem && <p id={id} data-slot="field-error" className="text-[13px] text-bad">{problem}</p>}
      {hint && <p className="text-[13px] text-muted">{hint}</p>}
    </div>
  )
}
