import { useState } from "react"
import { Check, Copy } from "./icons"

export function CopyButton({ what, text }: { what: string; text: string }) {
  const [said, say] = useState("")
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      say("Copied")
    } catch {
      say("Not copied")
    }
    setTimeout(() => say(""), 2000)
  }
  return (
    <button type="button" onClick={() => void copy()} className="-my-2 inline-flex min-h-11 flex-none cursor-pointer items-center gap-1.5 rounded-md text-sm font-medium text-accent">
      {said === "Copied" ? <Check size={16} /> : <Copy />}
      <span aria-live="polite">{said || "Copy"}</span>
      <span className="sr-only"> {what}</span>
    </button>
  )
}
