import { Button as Base, type ButtonProps } from "@ui-sdk/react/button"
import { cloneElement, type ReactElement } from "react"

const sizes = { wide: "min-h-12 w-full px-4 py-2", small: "min-h-11 flex-none px-3.5 py-1.5 text-sm" }
const shape =
  "inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-[10px] font-medium leading-tight transition-[filter,scale] duration-150 hover:brightness-95 active:scale-[0.98] motion-reduce:transition-none dark:hover:brightness-110"
const looks = {
  // White is readable on it in light and dark, also with the color of a business.
  main: "bg-linear-to-b from-(--button-top) to-(--button-end) text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.22),0_1px_2px_rgb(0_0_0/0.3)]",
  plain: "bg-fill text-ink",
  // The same, for on the page instead of in a card.
  raised: "bg-tab text-ink shadow-[0_0_0_1px_rgb(0_0_0/0.07),0_1px_2px_rgb(0_0_0/0.06)]",
  danger: "bg-linear-to-b from-[#cf2222] to-[#b01818] text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2),0_1px_2px_rgb(60_0_0/0.3)]",
  dangerPlain: "bg-fill text-bad",
}

// Grey, because a pale green one still looks as if it can be pressed.
const off = "bg-fill text-muted hover:brightness-100 active:scale-100 cursor-default"

type Style = { look?: keyof typeof looks; size?: keyof typeof sizes }

export function Button({ look = "main", size = "wide", ...props }: Omit<ButtonProps, "className"> & Style) {
  return <Base {...props} className={`${shape} ${sizes[size]} data-pending:cursor-default data-pending:opacity-70 ${look === "main" && props.disabled ? off : looks[look]}`} />
}

/** A link that looks like a button. */
export function ButtonLink({ look = "plain", size = "wide", children }: Style & { children: ReactElement<{ className?: string }> }) {
  return cloneElement(children, { className: `${shape} ${sizes[size]} ${looks[look]}` })
}
