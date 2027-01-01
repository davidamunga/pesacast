import { Link, useLocation, useNavigate } from "@tanstack/react-router"
import { cloneElement, useEffect, type ReactElement, type ReactNode } from "react"
import type { Business, Person } from "../api"
import { address } from "../api"
import { useAccent } from "../color"
import logo from "../logo.png"
import { isOwner, seesFigures } from "../roles"
import { Back, Bell, Check, Gear, Money, Phone, Plug, Warning } from "./icons"
import { Title } from "./page"
import { Picker } from "./ui/picker"

const remembered = "pesacast-business"
export const lastBusiness = () => localStorage.getItem(remembered)

/** What is around every page: the business, you, and the menu of a business. */
export function Frame({ person, business, all, children }: { person: Person; business?: Business; all: Business[]; children: ReactNode }) {
  const go = useNavigate()
  useEffect(() => {
    if (business) localStorage.setItem(remembered, business.id)
  }, [business])
  useAccent(business?.color)
  return (
    <div className="mx-auto grid max-w-[600px] grid-cols-[minmax(0,1fr)] gap-5 px-4 pt-4 pb-14 sm:gap-6 sm:px-0 sm:pt-8">
      <header className="grid grid-cols-[minmax(0,1fr)] gap-4">
        <div className="flex min-h-11 items-center justify-between gap-4">
          <div className="flex min-w-0 items-center gap-2.5">
            <Logo of={business} size={40} />
            {business ? (
              <div className="min-w-0 leading-snug">
                <p className="text-[13px] text-muted">PesaCast</p>
                {all.length > 1 || business.manage ? (
                  <Picker
                    label="Business"
                    look="title"
                    items={[...all.map((b) => ({ value: b.id, label: b.name })), { value: everything, label: "All businesses" }]}
                    value={business.id}
                    onPick={(id) => void (id === everything ? go({ to: "/businesses" }) : go({ to: "/b/$business", params: { business: id } }))}
                  />
                ) : (
                  <Link to="/b/$business" params={{ business: business.id }} className="block truncate rounded-md font-semibold">{business.name}</Link>
                )}
              </div>
            ) : (
              <p className="text-base font-semibold">PesaCast</p>
            )}
          </div>
          <Link to="/account" activeOptions={exactly} className="flex min-h-11 min-w-11 flex-none items-center justify-end gap-2.5 rounded-md text-sm font-medium text-muted hover:text-ink">
            <span className="sr-only">Your account: </span>
            <span className="max-w-44 truncate max-sm:sr-only">{person.name}</span>
            <Initials name={person.name} />
          </Link>
        </div>
        {/* Without the figures there is only the page of payments. */}
        {business && seesFigures(person) && <Menu business={business.id} owner={isOwner(person)} />}
      </header>
      {children}
    </div>
  )
}

/** The logo of a business, or PesaCast's own. */
export function Logo({ of, size }: { of?: Business; size: number }) {
  const src = of?.logo ? address("/api/businesses/{business}/logo", { in: { business: of.id }, query: { v: of.logo } }) : logo
  return <img src={src} alt="" width={size} height={size} className="flex-none rounded-lg object-contain" style={{ width: size, height: size }} />
}

const everything = "all"

// Without it, the router marks the links to every page above this one as the current page.
const exactly = { exact: true }

function Menu({ business, owner }: { business: string; owner: boolean }) {
  // Which part of a business the address is about. Settings are around all of them, and your account is about none.
  const part = useLocation({ select: ({ pathname }) => (pathname.startsWith("/b/") ? (pathname.split("/")[3] ?? "payments").replace("look", "settings") : pathname.startsWith("/settings") ? "settings" : "") })
  const tab = (name: string) => ({
    activeOptions: exactly,
    "aria-current": part === name ? ("page" as const) : undefined,
    className:
      "flex min-h-11 flex-auto items-center justify-center gap-2 rounded-[10px] px-0.5 text-[13px] font-medium max-[359px]:text-[11px] sm:flex-1 sm:px-2 sm:text-sm text-muted hover:text-ink aria-[current]:bg-tab aria-[current]:text-ink aria-[current]:shadow-[0_0_0_1px_rgb(0_0_0/0.07),0_1px_2px_rgb(0_0_0/0.06)] aria-[current]:[&>span]:text-accent",
  })
  return (
    <nav aria-label="Menu" className="flex gap-0.5 rounded-[14px] bg-track p-1 sm:gap-1">
      <Link to="/b/$business" params={{ business }} {...tab("payments")}>
        <span className="hidden sm:block"><Money /></span>
        Payments
      </Link>
      <Link to="/b/$business/numbers" params={{ business }} {...tab("numbers")}>
        <span className="hidden sm:block"><Phone /></span>
        Numbers
      </Link>
      {owner && (
        <Link to="/b/$business/alerts" params={{ business }} {...tab("alerts")}>
          <span className="hidden sm:block"><Bell /></span>
          Alerts
        </Link>
      )}
      {owner && (
        <Link to="/b/$business/integrations" params={{ business }} {...tab("integrations")}>
          <span className="hidden sm:block"><Plug /></span>
          Integrations
        </Link>
      )}
      {owner && (
        <Link to="/settings" {...tab("settings")}>
          <span className="hidden sm:block"><Gear /></span>
          Settings
        </Link>
      )}
    </nav>
  )
}

export function Initials({ name }: { name: string }) {
  const words = name.split(" ")
  const letters = [words[0], words.length > 1 ? words.at(-1) : ""].map((w) => [...(w ?? "")][0] ?? "").join("")
  return (
    <span aria-hidden className="grid size-9 flex-none place-items-center rounded-full bg-track text-[13px] font-semibold text-ink uppercase">
      {letters}
    </span>
  )
}

/** The way up from a page. */
export function Up({ children }: { children: ReactElement<{ className?: string; children?: ReactNode; activeOptions?: typeof exactly }> }) {
  return cloneElement(children, {
    activeOptions: exactly,
    className: "-my-2 inline-flex min-h-11 max-w-full items-center gap-1.5 justify-self-start rounded-md font-medium text-muted hover:text-ink",
    children: (
      <>
        <Back />
        <span className="truncate">{children.props.children}</span>
      </>
    ),
  })
}

/** The top of a page, with what you can do there. */
/** What goes with it is on the right. On a phone that is below, or still on the right if it is `beside`. */
export function Heading({ title, text, beside, children }: { title: string; text?: ReactNode; beside?: boolean; children?: ReactNode }) {
  return (
    <div className={`flex items-center justify-between gap-x-4 gap-y-3 px-1 ${beside ? "*:last:flex-none" : "flex-wrap"}`}>
      <div className="grid min-w-0 gap-1 wrap-anywhere">
        <Title key={title}>{title}</Title>
        {text && <p className="text-muted">{text}</p>}
      </div>
      {children}
    </div>
  )
}

/** One thing in a card: a picture, two lines, and what goes with it on the right, or below if it is `wide` and does not fit. Instead of an icon it can have the `initials` of someone. */
export function Line({ icon, initials, warn, wide, title, text, children }: { icon?: ReactNode; initials?: string; warn?: boolean; wide?: boolean; title: ReactNode; text?: ReactNode; children?: ReactNode }) {
  return (
    <div className={`flex min-h-[68px] items-center gap-x-3.5 gap-y-1 px-4 py-3 ${wide ? "flex-wrap" : ""}`}>
      {initials === undefined ? <span className={`grid size-10 flex-none place-items-center rounded-xl ${warn ? "bg-warn-tint text-warn" : "bg-fill text-ink"}`}>{icon}</span> : <Initials name={initials} />}
      <div className={`flex-1 ${wide ? "min-w-36" : "min-w-0"}`}>
        <p className="font-medium wrap-anywhere">{title}</p>
        {text && <p className="text-[13px] text-muted wrap-anywhere">{text}</p>}
      </div>
      {children}
    </div>
  )
}

export const Lines = ({ label, children }: { label?: string; children: ReactNode }) => (
  <Panel>
    <ul aria-label={label} className="divide-y divide-line">
      {children}
    </ul>
  </Panel>
)

export function Part({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section aria-label={title} className="grid grid-cols-[minmax(0,1fr)] gap-2.5">
      <div className="flex min-h-8 items-center justify-between gap-4 px-1">
        <h2 className="font-semibold">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  )
}

/** What a change says after it sent you to another page. */
export function Said() {
  const said = useLocation({ select: (l) => l.state.said })
  return (
    <div role="status" className="empty:hidden">
      {said && (
        <p className="flex items-center gap-2.5 rounded-xl bg-tint px-4 py-3 font-medium text-green">
          <Check />
          {said}
        </p>
      )}
    </div>
  )
}

export function Panel({ label, children }: { label?: string; children: ReactNode }) {
  return (
    <section aria-label={label} className="overflow-hidden rounded-2xl bg-card shadow-card">
      {children}
    </section>
  )
}

/** One line of facts about a payment. */
export function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-4 border-t border-line px-5 py-2.5 first:border-t-0">
      <dt className="flex-none text-muted">{name}</dt>
      <dd className="min-w-0 text-right font-medium wrap-anywhere">{children}</dd>
    </div>
  )
}

/** Something that can lose money or payments if nobody reads it. */
export const Warn = ({ children }: { children: ReactNode }) => (
  <p className="flex gap-2.5 rounded-xl bg-warn-tint px-4 py-3 text-warn">
    <Warning />
    <span className="min-w-0 flex-1">{children}</span>
  </p>
)

export const Caution = () => <p className="px-1 text-[13px] text-muted">A message isn’t proof of payment. For large amounts, check your M-PESA or till balance.</p>
