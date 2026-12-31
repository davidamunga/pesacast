import { useQuery } from "@tanstack/react-query"
import { Link, type LinkProps } from "@tanstack/react-router"
import { useEffect, useId, useState, type ReactElement, type ReactNode } from "react"
import { Refusal, type Messages } from "../../api"
import { Up, Warn } from "../../components/frame"
import { Down, Lock } from "../../components/icons"
import { Title } from "../../components/page"
import { Button } from "../../components/ui/button"
import { messages, queries } from "../../session"
import { Trouble } from "../states"

/** An owner's own. These forms also ask for the password of a provider. */
export const yours = { name: "current" as const, label: "Your PesaCast password", hint: "To make sure it’s you.", type: "password", autoComplete: "current-password", missing: "Enter your PesaCast password.", autoFocus: false }

export const changedMessages = () => queries.invalidateQueries(messages)

/** What is around each page about email or SMS. */
export function ForMessages({ up, name, children }: { up: ReactElement<{ className?: string; children?: ReactNode }>; name: string; children: (all: Messages) => ReactNode }) {
  const found = useQuery(messages)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Up>{up}</Up>
      {found.data ? (
        children(found.data)
      ) : found.error ? (
        <>
          <Title unseen>{name}</Title>
          <Trouble error={found.error} again={() => void found.refetch()} />
        </>
      ) : (
        <div role="status" aria-label="Loading" className="wait bone h-72 rounded-2xl" />
      )}
    </main>
  )
}

export const toSettings = <Link to="/settings">Settings</Link>
export const cancelTo = (to: LinkProps["to"]) => <Link to={to}>Cancel</Link>

export const Rule = () => <div className="h-px bg-line" />

/** Two fields beside each other, or below on a phone. */
export const Beside = ({ children }: { children: ReactNode }) => <div className="grid items-start gap-4 sm:grid-cols-2">{children}</div>

/** A password or key that is kept. The page never gets it. */
export function Kept({ label, replace }: { label: string; replace: () => void }) {
  return (
    <div className="grid gap-1.5">
      <p className="text-sm font-medium">{label}</p>
      <div className="flex min-h-[46px] items-center justify-between gap-3 rounded-[10px] bg-fill pl-3.5">
        <span className="flex items-center gap-2"><Lock />Saved</span>
        <Button size="small" look="plain" onClick={replace}>Replace<span className="sr-only"> the {label.toLowerCase()}</span></Button>
      </div>
      <p className="text-[13px] text-muted">It can’t be shown again, only replaced.</p>
    </div>
  )
}

/** Something that most people can leave closed. */
export function More({ title, text, open, toggle, children }: { title: string; text: string; open: boolean; toggle: (open: boolean) => void; children: ReactNode }) {
  const id = useId()
  return (
    <div className="rounded-xl bg-fill">
      <button type="button" aria-expanded={open} aria-controls={id} onClick={() => toggle(!open)} className="flex min-h-[60px] w-full cursor-pointer items-center gap-3 rounded-xl px-4 py-2.5 text-left">
        <span className="min-w-0 flex-1">
          <span className="block font-medium">{title}</span>
          <span className="block text-[13px] text-muted wrap-anywhere">{text}</span>
        </span>
        <span className={open ? "rotate-180" : ""}><Down /></span>
      </button>
      <div id={id} hidden={!open} className="px-1 pb-1">
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4 rounded-[9px] bg-card px-3 py-4">{children}</div>
      </div>
    </div>
  )
}

/** On top after a test that failed. The field that is most likely wrong says the rest. */
export function NotSaved({ kept }: { kept: boolean }) {
  // It is above what was pressed.
  useEffect(() => void window.scrollTo({ top: 0 }), [])
  return (
    <Warn>
      <strong className="font-semibold">The test failed, so nothing was saved.</strong> {kept ? "What you had before stays on. " : ""}Everything you filled in is still here.
    </Warn>
  )
}

/** Shows what was asked for, to compare with a guide. */
export function Request({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  return (
    <More title="See what your server sent" text="To compare with your provider’s guide. The key is hidden." open={open} toggle={setOpen}>
      <pre tabIndex={0} aria-label="What your server sent" className="overflow-x-auto font-mono text-[13px] leading-relaxed">{text}</pre>
    </More>
  )
}

export const failed = ({ field, message }: { field?: Refusal["field"]; message: string }) => new Refusal("invalid", message, field)
