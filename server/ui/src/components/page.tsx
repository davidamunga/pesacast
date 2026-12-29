import { useEffect, useRef, type ReactNode } from "react"
import logo from "../logo.png"

/** One centred card, for everything before the admin itself. */
export function Card({ title, text, children }: { title: string; text?: ReactNode; children?: ReactNode }) {
  return (
    <div className="grid min-h-dvh content-center justify-items-center px-4 py-10">
      <main className="grid w-full max-w-[420px] gap-6 rounded-[20px] bg-card px-5 py-6 shadow-card sm:p-8">
        <div className="grid justify-items-center gap-4 text-center">
          <img src={logo} alt="PesaCast" width={72} height={72} />
          <div className="grid gap-1.5">
            <Title>{title}</Title>
            {text && <p className="text-balance text-muted wrap-anywhere">{text}</p>}
          </div>
        </div>
        {children && <div className="grid gap-4">{children}</div>}
      </main>
    </div>
  )
}

/** Takes the focus when the page opens, so a screen reader says where you are. A form's first field takes it instead. */
export function Title({ children, unseen }: { children: string; unseen?: boolean }) {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (!document.activeElement || document.activeElement === document.body) heading.current?.focus()
  }, [])
  return (
    <>
      <title>{children === "PesaCast" ? children : `${children} · PesaCast`}</title>
      <h1 ref={heading} tabIndex={-1} className={unseen ? "sr-only" : "text-2xl leading-tight font-semibold tracking-[-0.02em] text-balance outline-none"}>
        {children}
      </h1>
    </>
  )
}

/** Something to type on the server itself. It breaks between options, not inside one. */
export function Command({ children }: { children: string }) {
  return (
    <code className="block rounded-[10px] bg-fill px-3.5 py-3 font-mono text-[13px] leading-relaxed wrap-anywhere select-all">
      {children.split(/ (?=--)/).map((part, i) => (
        <span key={i}>
          {i > 0 && " "}
          <span className="inline-block">{part}</span>
        </span>
      ))}
    </code>
  )
}

export function OnServer({ children }: { children: string }) {
  return (
    <>
      <Command>{`pesacast-server ${children}`}</Command>
      <p className="text-[13px] text-muted">
        With Docker, put <code className="font-mono">docker compose exec server</code> in front.
      </p>
    </>
  )
}
