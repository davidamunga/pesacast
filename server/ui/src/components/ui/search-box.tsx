import { Input } from "@ui-sdk/react/input"
import { useRef } from "react"
import { Close, Find } from "../icons"

export function SearchBox({ label, value, onType }: { label: string; value: string; onType: (value: string) => void }) {
  const box = useRef<HTMLInputElement>(null)
  const clear = () => {
    onType("")
    box.current?.focus()
  }
  return (
    <search className="relative block text-muted">
      <span className="pointer-events-none absolute inset-y-0 left-3.5 grid place-items-center">
        <Find />
      </span>
      <Input
        ref={box}
        aria-label={label}
        placeholder={label}
        value={value}
        onValueChange={onType}
        onKeyDown={(e) => e.key === "Escape" && value && clear()}
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        enterKeyHint="search"
        className="min-h-12 w-full rounded-[14px] border border-edge bg-card py-2 pr-12 pl-11 text-base text-ink text-ellipsis placeholder:text-muted placeholder:opacity-100"
      />
      {value && (
        <button type="button" aria-label="Clear search" onClick={clear} className="absolute inset-y-0 right-0 grid w-12 cursor-pointer place-items-center rounded-[14px] hover:text-ink">
          <Close />
        </button>
      )}
    </search>
  )
}
