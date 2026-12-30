import { Select, SelectContent, SelectItem, SelectItemIndicator, SelectTrigger, SelectValue } from "@ui-sdk/react/select"
import { Check, Choose } from "../icons"

const looks = {
  box: "max-w-full min-h-11 rounded-[10px] bg-card px-3 text-sm font-medium shadow-[0_0_0_1px_var(--ring)] hover:bg-fill",
  // As tall for a finger as the rest, without moving what is above it.
  title: "relative after:absolute after:-inset-y-[11px] after:inset-x-0 max-w-[calc(100%+0.75rem)] -mx-1.5 rounded-md px-1.5 text-base leading-snug font-semibold hover:bg-fill",
}

/** Picks one from a short list. */
export function Picker({ label, look = "box", items, value, onPick }: { label: string; look?: keyof typeof looks; items: { value: string; label: string }[]; value: string; onPick: (value: string) => void }) {
  return (
    <Select items={items} value={value} onValueChange={(next) => next !== null && onPick(next)}>
      <SelectTrigger aria-label={label} className={`inline-flex min-w-0 cursor-pointer items-center gap-2 ${looks[look]}`}>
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
