import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from "@ui-sdk/react/segmented-control"

/** A row of a few choices, all in view. */
export function Segments<V extends string>({ label, items, value, onPick }: { label: string; items: readonly (readonly [V, string])[]; value: V; onPick: (value: V) => void }) {
  return (
    <SegmentedControl aria-label={label} value={value} onValueChange={(next) => next !== null && onPick(next as V)} className="relative isolate inline-flex rounded-xl bg-track px-1">
      <SegmentedControlIndicator className="absolute top-1 left-(--segmented-control-indicator-left) -z-1 h-9 w-(--segmented-control-indicator-width) rounded-[9px] bg-tab shadow-[0_0_0_1px_rgb(0_0_0/0.07),0_1px_2px_rgb(0_0_0/0.06)] transition-[left,width] duration-200 not-data-visible:hidden data-[activation-direction=none]:transition-none motion-reduce:transition-none" />
      {items.map(([v, name]) => (
        <SegmentedControlItem key={v} value={v} className="grid min-h-11 min-w-11 cursor-pointer place-items-center rounded-[9px] px-3 text-sm font-medium text-muted data-checked:text-ink">
          {name}
        </SegmentedControlItem>
      ))}
    </SegmentedControl>
  )
}
