import { Switch as Base, SwitchThumb } from "@ui-sdk/react/switch"

/** Turns something on or off at once. */
export function Switch({ label, on, busy, onFlip }: { label: string; on: boolean; busy?: boolean; onFlip: (on: boolean) => void }) {
  return (
    <Base
      aria-label={label}
      checked={on}
      aria-busy={busy || undefined}
      onCheckedChange={(next) => !busy && onFlip(next)}
      className="group grid h-11 w-[52px] flex-none cursor-pointer place-items-center rounded-full aria-busy:cursor-default aria-busy:opacity-70"
    >
      <span className="flex h-7 w-[46px] rounded-full bg-edge p-[3px] transition-colors duration-150 group-data-checked:bg-(--button-top) motion-reduce:transition-none">
        <SwitchThumb className="size-[22px] rounded-full bg-white shadow-[0_1px_2px_rgb(0_0_0/0.3)] transition-transform duration-150 data-checked:translate-x-[18px] motion-reduce:transition-none" />
      </span>
    </Base>
  )
}
