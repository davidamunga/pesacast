import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react"
import { flushSync } from "react-dom"
import { ask, Refusal, type Alert, type AlertForm, type Alerts as All, type AlertToTry, type AlertTried, type Business, type Payment, type Person, type Tried } from "../../api"
import { Act } from "../../components/act"
import { Form } from "../../components/form"
import { Fact, Heading, Panel, Part, Up, Warn } from "../../components/frame"
import { Back, Check, Close, Pencil, Plus, Send } from "../../components/icons"
import { Button, ButtonLink } from "../../components/ui/button"
import { TextArea, TextField } from "../../components/ui/field"
import { PickField } from "../../components/ui/picker"
import { Segments } from "../../components/ui/segments"
import { count, dayName, money, signed, time, who } from "../../format"
import { alerts, changed, numbers, tryAlert } from "../../payments"
import { queries } from "../../session"
import { ForAlerts, SetUpFirst, ToAlerts } from "."
import { ForAlert, NoTest, sendTest } from "./one"
import { blanks, cents, happens, hour, kindName, people, preview, sentence, texts, together, unknown, where, type Kind, type Only, type Way } from "./words"

type Extra = "where" | "lowest" | "highest" | "word" | "hours"

type Draft = {
  key: number
  kind: Kind
  /** An id, or "new" for someone with the name and address. */
  to: string
  name: string
  address: string
  text: string
  /** Which way the text was last written or checked for. */
  way: Way
  open?: boolean
  tried?: Tried
}

type Values = { direction: Way; has: Extra[]; where: string; lowest: string; highest: string; word: string; from: number; to: number; name: string; limit: string; actions: Draft[] }

const extras: [Extra, string][] = [["where", "Your number"], ["lowest", "Lowest amount"], ["highest", "Highest amount"], ["word", "Name"], ["hours", "Time of day"]]
const empty = { direction: "in" as Way, has: [] as Extra[], where: "till|", lowest: "", highest: "", word: "", from: 20, to: 6, name: "" }
const starts: Record<string, Partial<typeof empty>> = {
  large: { name: "Large payment", has: ["lowest"], lowest: "10,000" },
  late: { name: "Payment after closing time", has: ["hours"] },
  till: { name: "Every till payment", has: ["where"] },
  out: { name: "Money went out", direction: "out" },
}

let keys = 0

/** The next message: a way to send that is set up, and if possible someone who does not get one yet. */
function another(all: All, direction: Way, used: Draft[], you: Person, wanted?: Kind): Draft {
  const ways = wanted ? [wanted] : (["sms", "email"] as const).filter((k) => all[k].daily_limit > 0)
  const free = (kind: Kind) => all.recipients.find((r) => r.kind === kind && !used.some((a) => a.to === r.id))
  const kind = ways.find(free) ?? ways.find((k) => k !== used.at(-1)?.kind) ?? ways[0] ?? "sms"
  // The first email is most likely for you.
  const own = kind === "email" && !all.recipients.some((r) => r.address === you.email) && !used.some((a) => a.address === you.email)
  return { key: ++keys, kind, to: free(kind)?.id ?? "new", name: own ? you.name : "", address: own ? you.email : "", text: texts[kind][direction], way: direction }
}

export function NewAlert({ person, business }: { person: Person; business: Business }) {
  const { start = "" } = useParams({ strict: false })
  return (
    <ForAlerts business={business.id} name="New alert">
      {(all) => (all.sms.daily_limit || all.email.daily_limit ? <Editor key={start} you={person} business={business} all={all} start={starts[start]} /> : <><ToAlerts business={business.id} /><SetUpFirst /></>)}
    </ForAlerts>
  )
}

export function EditAlert({ person, business }: { person: Person; business: Business }) {
  return (
    <ForAlert business={business.id} deeper bare>
      {(a, all) => <Editor key={a.id} you={person} business={business} all={all} now={a} />}
    </ForAlert>
  )
}

function begin(all: All, you: Person, now?: Alert, start?: Partial<typeof empty>): Values {
  const limit = String(now?.sms_limit ?? Math.min(20, all.sms.daily_limit || 20))
  if (!now) {
    const v = { ...empty, ...start }
    return { ...v, limit, actions: [another(all, v.direction, [], you)] }
  }
  const to = people(now, all.recipients)
  const has = ([["where", now.account || now.number], ["lowest", now.lowest], ["highest", now.highest], ["word", now.word], ["hours", now.hours]] as const).flatMap(([k, set]) => (set ? [k] : []))
  return {
    ...empty, direction: now.direction, has, limit, name: now.name, word: now.word ?? "",
    where: now.account || now.number ? `${now.account ?? ""}|${now.number ?? ""}` : empty.where,
    lowest: now.lowest ? money(now.lowest) : "", highest: now.highest ? money(now.highest) : "",
    from: now.hours?.from ?? empty.from, to: now.hours?.to ?? empty.to,
    actions: to.length
      ? to.map((r) => ({ key: ++keys, kind: r.kind, to: r.id, name: "", address: "", text: now.actions.find((a) => a.recipient === r.id)!.text, way: now.direction }))
      : [another(all, now.direction, [], you)],
  }
}

/** What is wrong, by field, in the order of the page. Those with `now` are said before Save is pressed. */
function check(v: Values, all: All): Record<string, { text: string; now?: boolean }> {
  const wrong: Record<string, { text: string; now?: boolean }> = {}
  const has = (k: Extra) => v.has.includes(k)
  const low = cents(v.lowest), high = cents(v.highest)
  if (has("lowest") && !low) wrong.lowest = { text: "Enter an amount, like 10,000.", now: !!v.lowest.trim() }
  if (has("highest")) {
    if (!high) wrong.highest = { text: "Enter an amount, like 50,000.", now: !!v.highest.trim() }
    else if (has("lowest") && low && high < low) wrong.highest = { text: "This has to be at least the lowest amount.", now: true }
  }
  if (has("word") && !v.word.trim()) wrong.word = { text: "Enter a part of the name, like Kamau." }
  if (has("hours") && v.from === v.to) wrong.hours = { text: "Choose two different hours. For the whole day, remove this.", now: true }
  v.actions.forEach((a, i) => {
    const same = a.to === "new" ? -1 : v.actions.slice(0, i).findIndex((b) => b.to === a.to)
    if (same >= 0) wrong[`${a.key}.to`] = { text: `Message ${same + 1} already goes there.`, now: true }
    if (a.to === "new") {
      if (!a.name.trim()) wrong[`${a.key}.name`] = { text: "Enter who this is." }
      // The server looks closer. This keeps a slip from costing you a password.
      if (!(a.kind === "sms" ? /^\+?(\d[\s()-]*){9,15}$/ : /^\S+@\S+$/).test(a.address.trim())) wrong[`${a.key}.address`] = { text: a.kind === "sms" ? "Enter a mobile number, like 0712 345 678." : "Enter an email address, like jane@example.com." }
    }
    const odd = unknown(a.text)
    if (!a.text.trim()) wrong[`${a.key}.text`] = { text: "Write a message.", now: true }
    else if (odd) wrong[`${a.key}.text`] = { text: `${odd} can’t be filled in. Use one of the buttons below.`, now: true }
    else if ([...a.text.trim()].length > 1000) wrong[`${a.key}.text`] = { text: "Use at most 1,000 characters.", now: true }
  })
  if (!v.name.trim()) wrong.name = { text: "Enter a name for the alert." }
  const limit = /^\d{1,6}$/.test(v.limit.trim()) ? Number(v.limit) : 0, most = all.sms.daily_limit
  if (v.actions.some((a) => a.kind === "sms")) {
    if (limit < 1) wrong.sms_limit = { text: "Enter 1 or more.", now: !!v.limit.trim() }
    else if (most && limit > most) wrong.sms_limit = { text: `All alerts together can send ${most.toLocaleString("en-US")} SMS a day. Enter ${most.toLocaleString("en-US")} or less.`, now: true }
  }
  return wrong
}

function looksFor(v: Values) {
  const has = (k: Extra) => v.has.includes(k)
  const [account = "", number = ""] = v.where.split("|")
  return {
    direction: v.direction,
    ...(has("where") && { account: account as "" | "mpesa" | "till", ...(number && { number }) }),
    ...(has("lowest") && { lowest: cents(v.lowest) }),
    ...(has("highest") && { highest: cents(v.highest) }),
    ...(has("word") && { word: v.word.trim() }),
    ...(has("hours") && { hours: { from: v.from, to: v.to } }),
  }
}

/** The same a moment after the last change, so that not every letter asks the server. */
function useLater<T>(value: T) {
  const [later, setLater] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setLater(value), 400)
    return () => clearTimeout(timer)
  }, [value])
  return later
}

// The pages are in Kenya's time, like the server.
const hours = Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hour(h) }))

function Editor({ you, business, all, now, start }: { you: Person; business: Business; all: All; now?: Alert; start?: Partial<typeof empty> }) {
  const go = useNavigate()
  const own = useQuery(numbers(business.id)).data
  const [v, setV] = useState(() => begin(all, you, now, start))
  const [refused, setRefused] = useState<{ field?: string; text: string }>()
  const [tries, setTries] = useState(0) // of saving
  const [confirming, setConfirming] = useState(false)
  const [adding, setAdding] = useState(false)
  const [more, setMore] = useState(!v.name)
  const form = useRef<HTMLFormElement>(null)

  const wrong = check(v, all)
  if (refused?.field) wrong[refused.field] ??= { text: refused.text, now: true }
  const see = (field: string) => (wrong[field] && (tries > 0 || wrong[field].now) ? wrong[field].text : undefined)
  const set = (next: Partial<Values>) => (setRefused(undefined), setV((old) => ({ ...old, ...next })))
  const change = (key: number, next: Partial<Draft>) => (setRefused(undefined), setV((old) => ({ ...old, actions: old.actions.map((a) => (a.key === key ? { ...a, ...next } : a)) })))
  const has = (k: Extra) => v.has.includes(k)

  useEffect(() => {
    if (tries === 0 || confirming) return
    const at = form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')
    at?.scrollIntoView({ block: "center" })
    at?.focus({ preventScroll: true })
  }, [tries, confirming])

  const fits = !["lowest", "highest", "word", "hours"].some((k) => wrong[k])
  const good = v.actions.filter((a) => !wrong[`${a.key}.text`])
  const question = JSON.stringify(fits ? ({ ...looksFor(v), sms_limit: wrong.sms_limit ? all.sms.daily_limit || 1 : Number(v.limit) || 1, actions: good.map(({ kind, text }) => ({ kind, text })) } satisfies AlertToTry) : null)
  const asked = useLater(question)
  const tried = useQuery(tryAlert(business.id, useMemo(() => (JSON.parse(asked) as AlertToTry | null) ?? undefined, [asked])))
  const found = fits ? tried.data : undefined

  const named = (a: Draft) => (a.to === "new" ? a.name.trim() || "someone new" : all.recipients.find((r) => r.id === a.to)?.name ?? "")
  const to = v.actions.map((a) => ({ kind: a.kind, name: named(a) }))
  const seen: Only = {
    ...looksFor(v),
    lowest: has("lowest") ? (cents(v.lowest) ? money(cents(v.lowest)!) : "…") : undefined,
    highest: has("highest") ? (cents(v.highest) ? money(cents(v.highest)!) : "…") : undefined,
    word: has("word") ? v.word.trim() || "…" : undefined,
  }

  function turn(direction: Way) {
    if (direction === v.direction) return
    // A text of your own stays, and you are asked to look at it. It may say "got".
    set({ direction, actions: v.actions.map((a) => (a.text === texts[a.kind][v.direction] ? { ...a, text: texts[a.kind][direction], way: direction, tried: undefined } : a)) })
  }

  function no(error: unknown) {
    if (!(error instanceof Refusal)) return setRefused({ text: "Something went wrong. Try again." })
    const [, at, part] = /^actions\.(\d)\.(\w+)$/.exec(error.field ?? "") ?? []
    const key = at !== undefined && v.actions[Number(at)]?.key
    const field = key ? `${key}.${part === "recipient" ? "to" : part}` : error.field === "number" || error.field === "account" ? "where" : error.field
    setRefused({ field: field && ["where", "lowest", "highest", "word", "hours", "name", "sms_limit"].concat(v.actions.flatMap((a) => [`${a.key}.to`, `${a.key}.text`])).includes(field) ? field : undefined, text: error.message })
  }

  async function save(actions: Draft[]) {
    const body: AlertForm = { ...looksFor(v), name: v.name.trim(), sms_limit: wrong.sms_limit ? 1 : Number(v.limit) || 1, actions: actions.map((a) => ({ recipient: a.to, text: a.text })) }
    const alert = now ? now.id : (await ask("post", "/api/businesses/{business}/alerts", body, { in: { business: business.id } })).id
    if (now) await ask("patch", "/api/businesses/{business}/alerts/{alert}", body, { in: { business: business.id, alert } })
    await changed(business.id)
    const gets = together(to.map((r) => `${r.kind === "sms" ? "an SMS" : "an email"} to ${r.name}`))
    await go({ to: "/b/$business/alerts/$alert", params: { business: business.id, alert }, state: { said: now ? "Saved." : `Saved and on. The next payment that fits sends ${gets}.` }, replace: true })
  }

  async function press() {
    setTries((n) => n + 1)
    if (Object.keys(wrong).some((k) => k !== refused?.field)) return
    setRefused(undefined)
    if (v.actions.some((a) => a.to === "new")) return setConfirming(true)
    try {
      await save(v.actions)
    } catch (error) {
      no(error)
      setTries((n) => n + 1)
    }
  }

  async function confirm(proof: { current: string; two_step?: string }) {
    const fresh = v.actions.filter((a) => a.to === "new")
    let ids: string[]
    try {
      ids = (await ask("post", "/api/businesses/{business}/recipients", { people: fresh.map(({ kind, name, address }) => ({ kind, name, address })), ...proof }, { in: { business: business.id } })).ids
    } catch (error) {
      const [, at, part] = (error instanceof Refusal && /^people\.(\d)\.(\w+)$/.exec(error.field ?? "")) || []
      const one = at !== undefined && fresh[Number(at)]
      if (!one) throw error
      setRefused({ field: `${one.key}.${part}`, text: (error as Refusal).message })
      return setConfirming(false)
    }
    // From here on they are in the list, also if the alert itself is refused.
    const actions = v.actions.map((a) => (a.to === "new" ? { ...a, to: ids[fresh.indexOf(a)]! } : a))
    try {
      await save(actions)
    } catch (error) {
      await queries.invalidateQueries({ queryKey: alerts(business.id).queryKey })
      setV({ ...v, actions })
      no(error)
      setConfirming(false)
    }
  }

  const title = now ? `Edit ${now.name}` : "New alert"
  if (confirming) return <Confirm title={title} button={now ? "Save" : "Save and turn on"} what={happens(seen, own)} fresh={v.actions.filter((a) => a.to === "new")} back={() => setConfirming(false)} send={confirm} />

  const places = [{ value: "till|", label: "Any till" }, { value: "mpesa|", label: "Any M-PESA number" }, ...(own ?? []).map((n) => ({ value: `|${n.id}`, label: n.name }))]
  if (!places.some((p) => p.value === v.where)) {
    const [account, number] = v.where.split("|")
    const name = where({ account, number }, own)
    places.push({ value: v.where, label: name.charAt(0).toUpperCase() + name.slice(1) })
  }
  const box = (k: Extra, what: string, children: ReactNode) =>
    has(k) && (
      <div key={k} className="relative border-t border-line px-4 pt-3.5 pb-4">
        {children}
        <button type="button" aria-label={`Remove ${what}`} onClick={() => set({ has: v.has.filter((x) => x !== k) })} className="absolute top-0.5 right-1 grid size-11 cursor-pointer place-items-center rounded-[10px] text-muted hover:text-ink">
          <Close />
        </button>
      </div>
    )
  const text = { required: false, autoComplete: "off", missing: "" }
  const sms = v.actions.some((a) => a.kind === "sms")
  const wide = more || !!see("name") || !!see("sms_limit")
  return (
    <>
      <Up>
        {now ? <Link to="/b/$business/alerts/$alert" params={{ business: business.id, alert: now.id }}>{now.name}</Link> : <Link to="/b/$business/alerts/new" params={{ business: business.id }}>Add an alert</Link>}
      </Up>
      <Heading title={title} text={now ? "Nothing changes until you save." : "Nothing is sent until you save."} />
      <form
        ref={form}
        noValidate
        className="grid grid-cols-[minmax(0,1fr)] gap-6"
        // Enter in a field does not save: the button says what will happen.
        onSubmit={(e) => e.preventDefault()}
      >
        <Part title="When">
          <Panel>
            <div className="p-4">
              <Segments label="What happens" items={[["in", "Money comes in"], ["out", "Money goes out"]]} value={v.direction} onPick={turn} />
            </div>
            {box("where", "your number", <PickField label="Your number" items={places} value={v.where} problem={see("where")} onPick={(where) => set({ where })} />)}
            {box("lowest", "lowest amount", <TextField {...text} name="lowest" label="Lowest amount" before="KES" inputMode="decimal" value={v.lowest} problem={see("lowest")} onEdit={(lowest) => set({ lowest })} />)}
            {box("highest", "highest amount", <TextField {...text} name="highest" label="Highest amount" before="KES" inputMode="decimal" value={v.highest} problem={see("highest")} onEdit={(highest) => set({ highest })} />)}
            {box("word", "name", <TextField {...text} name="word" label="The other person’s name has" placeholder="Like Kamau" maxLength={80} spellCheck={false} value={v.word} problem={see("word")} onEdit={(word) => set({ word })} />)}
            {box("hours", "time of day", (
              <fieldset className="grid gap-2">
                <legend className="mb-2 text-sm font-medium">Time of day</legend>
                <div className="grid grid-cols-2 items-start gap-2.5">
                  <PickField label="From" items={hours} value={String(v.from)} problem={see("hours")} onPick={(from) => set({ from: Number(from) })} />
                  <PickField label="To" items={hours} value={String(v.to)} onPick={(to) => set({ to: Number(to) })} />
                </div>
                {v.to < v.from && <p className="text-[13px] text-muted">Until {hour(v.to)} the next day.</p>}
              </fieldset>
            ))}
            {v.has.length < extras.length && (
              <div className="border-t border-line px-4 py-2.5">
                {adding ? (
                  <>
                    <p className="pt-1 pb-2 text-[13px] text-muted">Only payments that fit everything above count. Add:</p>
                    <div className="flex flex-wrap gap-2 pb-1.5">
                      {extras.filter(([k]) => !has(k)).map(([k, name]) => (
                        <Chip key={k} onPress={() => (setAdding(false), set({ has: [...v.has, k] }))}>{name}</Chip>
                      ))}
                    </div>
                  </>
                ) : (
                  <button type="button" onClick={() => setAdding(true)} className={plainText}>Add a condition</button>
                )}
              </div>
            )}
          </Panel>
        </Part>

        <Part title="Then send">
          {v.actions.map((a, i) => (
            <OneMessage
              key={a.key} draft={a} index={i} alone={v.actions.length === 1} all={all} business={business} direction={v.direction} name={v.name} example={found?.examples[0]}
              cost={found?.actions[good.indexOf(a)]} see={(field) => see(`${a.key}.${field}`)} change={(next) => change(a.key, next)}
              turn={(kind) => {
                const fresh = another(all, v.direction, v.actions.filter((b) => b !== a), you, kind)
                change(a.key, { ...fresh, key: a.key, tried: undefined, ...(a.text !== texts[a.kind][v.direction] && { text: a.text, way: a.way }) })
              }}
              remove={() => set({ actions: v.actions.filter((b) => b !== a) })}
            />
          ))}
          <p className="px-1 text-[13px] text-muted">If a payment reaches your server more than an hour late, nothing is sent.</p>
          {v.actions.length < 5 && (
            <div className="flex">
              <Button type="button" look="raised" size="small" onClick={() => set({ actions: [...v.actions, another(all, v.direction, v.actions, you)] })}>
                <Plus />
                Add another message
              </Button>
            </div>
          )}
        </Part>

        <Part title="What it would have done">
          <WouldHave fits={fits} found={found} error={tried.error} sms={sms} limit={wrong.sms_limit ? undefined : Number(v.limit)} />
        </Part>

        <Part title={sms ? "Name and limit" : "Name"}>
          <Panel>
            {wide ? (
              <div className="grid gap-4 p-4">
                <TextField {...text} name="name" label="Name of the alert" maxLength={80} value={v.name} problem={see("name")} onEdit={(name) => (setMore(true), set({ name }))} />
                {sms && <TextField {...text} name="sms_limit" label="Most SMS a day from this alert" hint={`A long message counts as 2 or more.${all.sms.daily_limit ? ` All alerts together can send ${all.sms.daily_limit.toLocaleString("en-US")} a day.` : ""}`} inputMode="numeric" value={v.limit} problem={see("sms_limit")} onEdit={(limit) => (setMore(true), set({ limit }))} />}
              </div>
            ) : (
              <div className="flex min-h-[68px] items-center gap-3.5 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium wrap-anywhere">{v.name}</p>
                  <p className="text-[13px] text-muted">{sms ? `At most ${v.limit} SMS a day` : "Emails have no limit of their own"}</p>
                </div>
                <Button type="button" look="plain" size="small" onClick={() => setMore(true)}>Change<span className="sr-only"> name{sms && " and limit"}</span></Button>
              </div>
            )}
          </Panel>
        </Part>

        <div className="sticky bottom-0 z-2 -mx-4 -mb-14 grid gap-3 border-t border-line bg-card px-4 pt-3.5 pb-[max(1rem,env(safe-area-inset-bottom))] shadow-[0_-8px_24px_-12px_rgb(0_0_0/0.2)] sm:rounded-t-2xl">
          <p className="line-clamp-3 font-medium wrap-anywhere sm:line-clamp-none">{sentence(seen, to, own)}</p>
          <p role="alert" className="text-sm text-bad empty:hidden">
            {refused && !refused.field ? refused.text : tries > 0 && Object.keys(wrong).length > 0 ? "Something above still has to be fixed." : null}
          </p>
          <div className="flex gap-2.5">
            <Button type="button" pendingAnnouncement="One moment" onClick={press}>{now ? "Save" : "Save and turn on"}</Button>
            <div className="flex-none">
              <ButtonLink>
                {now ? <Link to="/b/$business/alerts/$alert" params={{ business: business.id, alert: now.id }}>Cancel</Link> : <Link to="/b/$business/alerts" params={{ business: business.id }}>Cancel</Link>}
              </ButtonLink>
            </div>
          </div>
        </div>
      </form>
    </>
  )
}

const plainText = "-mx-1 inline-flex min-h-11 cursor-pointer items-center rounded-md px-1 font-medium text-accent hover:underline"

const Chip = ({ label, onPress, children }: { label?: string; onPress: () => void; children: string }) => (
  <button type="button" aria-label={label} onClick={onPress} className="inline-flex min-h-11 cursor-pointer items-center rounded-[10px] bg-fill px-3.5 text-sm font-medium hover:brightness-95 dark:hover:brightness-110">{children}</button>
)

type Cost = { low: number; high: number; unusual: boolean }

function OneMessage({ draft: a, index, alone, all, business, direction, name, example, cost, see, change, turn, remove }: {
  draft: Draft; index: number; alone: boolean; all: All; business: Business; direction: Way; name: string; example?: Payment; cost?: Cost
  see: (field: string) => string | undefined; change: (next: Partial<Draft>) => void; turn: (kind: Kind) => void; remove: () => void
}) {
  const box = useRef<HTMLTextAreaElement>(null)
  const cursor = useRef<number>(undefined)
  const sms = a.kind === "sms", label = `Message ${index + 1}`, wrongText = see("text")
  const open = a.open || !!wrongText
  const to = all.recipients.find((r) => r.id === a.to)
  const both = (all.sms.daily_limit > 0 && all.email.daily_limit > 0) || !all[a.kind].daily_limit
  const text = { required: false, autoComplete: "off", missing: "" }

  function insert(blank: string) {
    const at = Math.min(cursor.current ?? a.text.length, a.text.length), next = `[${blank}]`
    flushSync(() => change({ text: a.text.slice(0, at) + next + a.text.slice(at), way: direction, tried: undefined }))
    cursor.current = at + next.length
    box.current?.focus()
    box.current?.setSelectionRange(cursor.current, cursor.current)
  }

  return (
    <Panel label={label}>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-4 p-4">
        {!alone && (
          <div className="-mt-2 -mr-2 -mb-2 flex items-center justify-between">
            <h3 className="font-semibold">{label}</h3>
            <button type="button" aria-label={`Remove message ${index + 1}`} onClick={remove} className="grid size-11 cursor-pointer place-items-center rounded-[10px] text-muted hover:text-ink"><Close /></button>
          </div>
        )}
        {both ? (
          <div><Segments label={`${label}, how to send it`} items={[["sms", "SMS"], ["email", "Email"]]} value={a.kind} onPick={(kind) => kind !== a.kind && turn(kind)} /></div>
        ) : (
          <p className="text-[13px] text-muted">By {kindName[a.kind]}. For {sms ? "email" : "SMS"} too, set it up in Settings first.</p>
        )}
        {!all[a.kind].daily_limit && <Warn>{sms ? "SMS" : "Email"} is not set up, so this can’t go out.</Warn>}
        <PickField
          label="To" value={a.to} problem={see("to")}
          items={[...all.recipients.filter((r) => r.kind === a.kind).map((r) => ({ value: r.id, label: `${r.name}, ${r.address}` })), { value: "new", label: "Someone new" }]}
          onPick={(to) => change({ to, tried: undefined })}
        />
        {a.to === "new" && (
          <div className="grid gap-3.5 rounded-xl bg-fill p-3.5">
            <TextField {...text} name={`name-${a.key}`} label="Their name" maxLength={80} value={a.name} problem={see("name")} onEdit={(name) => change({ name })} />
            {sms ? (
              <TextField {...text} key="sms" name={`address-${a.key}`} label="Phone number" type="tel" inputMode="tel" placeholder="0712 345 678" value={a.address} problem={see("address")} onEdit={(address) => change({ address })} />
            ) : (
              // Not of type email: the server says what is wrong, also with a space at the end.
              <TextField {...text} key="email" name={`address-${a.key}`} label="Email address" inputMode="email" autoCapitalize="none" spellCheck={false} placeholder="jane@example.com" value={a.address} problem={see("address")} onEdit={(address) => change({ address })} />
            )}
            <p className="text-[13px] text-muted">They will get names and amounts of your payments, which your {kindName[a.kind]} provider sees too. We ask for your password when you save.</p>
          </div>
        )}
        <div className="grid gap-1 rounded-xl bg-fill p-3.5">
          <p className="whitespace-pre-wrap wrap-anywhere">
            <span className="sr-only">It says: </span>
            {preview(a.text, business.name, example).map((t, i) => (t.from ? <span key={i} className="font-semibold text-green">{t.text}</span> : t.text))}
          </p>
          <p className="text-[13px] text-muted">{costs(a, name, wrongText, cost)}</p>
          {sms && cost?.unusual && <p className="text-[13px] text-warn">An emoji or unusual letter makes this SMS cost more.</p>}
        </div>
        {a.way !== direction && (
          <div className="grid gap-2">
            <Warn>You wrote this for money {direction === "out" ? "coming in" : "going out"}. Check the words.</Warn>
            <div className="flex"><Button type="button" look="plain" size="small" onClick={() => change({ way: direction })}>It is right</Button></div>
          </div>
        )}
        {open && (
          <div className="grid gap-2.5">
            <TextArea ref={box} prose name={`text-${a.key}`} label="Message" hint="Words in [ ] are filled in from the payment. Add one where your cursor is:" problem={wrongText} value={a.text} rows={4} onEdit={(text) => change({ text, way: direction, open: true, tried: undefined })} onCursor={(at) => (cursor.current = at)} />
            <div className="flex flex-wrap gap-2">
              {blanks.map((b) => (
                <Chip key={b} label={`Add ${b} to message ${index + 1}`} onPress={() => insert(b)}>{b.charAt(0).toUpperCase() + b.slice(1)}</Chip>
              ))}
            </div>
          </div>
        )}
        <div className="flex flex-wrap gap-2.5">
          {to && !a.tried?.ok && !wrongText && all[a.kind].daily_limit > 0 && (
            <Act look="plain" size="small" act={async () => {
              change({ tried: undefined })
              change({ tried: await sendTest(business.id, to, name.trim(), a.text) })
              void queries.invalidateQueries({ queryKey: alerts(business.id).queryKey })
            }}>
              <Send />
              Send a test to {to.name}{sms && cost && `, ${cost.high} SMS`}
            </Act>
          )}
          {open ? (
            !wrongText && <Button type="button" look="plain" size="small" onClick={() => change({ open: false })}>Done with the text</Button>
          ) : (
            <Button type="button" look="plain" size="small" onClick={() => change({ open: true })}>
              <Pencil />
              Change the text<span className="sr-only"> of message {index + 1}</span>
            </Button>
          )}
        </div>
        <div role="status" className="empty:hidden">
          {a.tried && to && (a.tried.ok ? <p className="flex items-center gap-2 font-medium text-green"><Check />Test sent to {to.name}. Check that it arrived.</p> : <NoTest kind={a.kind} tried={a.tried} />)}
        </div>
        {a.to === "new" && <p className="text-[13px] text-muted">You can send a test after you save.</p>}
      </div>
    </Panel>
  )
}

function costs(a: Draft, name: string, wrong?: string, cost?: Cost) {
  if (!a.text.trim()) return "Nothing to send yet"
  if (a.kind === "email") return `Subject: ${name.trim() || "the name of the alert"}`
  if (wrong || !cost) return "An SMS"
  return cost.high > cost.low ? `Costs up to ${cost.high} SMS, because some names are longer` : `Costs ${cost.high} SMS`
}

function WouldHave({ fits, found, error, sms, limit }: { fits: boolean; found?: AlertTried; error: Error | null; sms: boolean; limit?: number }) {
  const [see, setSee] = useState(false)
  const many = (n: number) => n.toLocaleString("en-US")
  const went = found && [sms && `${many(found.sms)} SMS`, found.emails > 0 && count(found.emails, "email")].filter(Boolean).join(" and ")
  return (
    <Panel>
      <div className="p-4">
        <div role="status" aria-atomic="true">
          <p className="text-lg leading-snug font-semibold tracking-[-0.01em]">
            {!fits ? "Fix what is marked in red to see what this alert finds" : found ? (found.matches ? `${count(found.matches, "payment")} in the last ${found.days} days` : `No payment in the last ${found.days} days`) : error ? "This can’t be shown now" : "Looking at your payments…"}
          </p>
          {found && <p className="text-muted">{!found.matches ? "The alert can still be right. Check what it looks for." : went && `This alert would have sent ${went}.`}</p>}
          {!fits ? null : !found && error && <p className="text-muted">{error instanceof Refusal ? error.message : "You can still save."}</p>}
          {found && found.matches > 0 && sms && limit && (found.over ? <p className="text-warn">{many(found.over)} of these SMS would not have gone out, because of the limit of {many(limit)} a day.</p> : <p className="text-muted">Busiest day: {many(found.busiest)} SMS. Its limit is {many(limit)} a day.</p>)}
          {found?.partly && <p className="text-muted">You have so many payments that only the newest were looked at.</p>}
        </div>
        {!!found?.matches && <button type="button" aria-expanded={see} onClick={() => setSee(!see)} className={`${plainText} mt-0.5 -mb-2.5`}>{see ? "Hide them" : "Show them"}</button>}
      </div>
      {see && found && found.examples.length > 0 && (
        <ul aria-label="The newest of them" className="divide-y divide-line border-t border-line">
          {found.examples.map((p) => (
            <li key={p.id} className="flex items-start justify-between gap-4 px-4 py-2.5">
              <div className="min-w-0">
                <p className="font-medium wrap-anywhere">{who(p)}</p>
                <p className="text-[13px] text-muted">{dayName(p.time)}, {time(p.time)}</p>
              </div>
              <p className={`flex-none font-semibold tabular-nums ${p.direction === "received" ? "text-green" : ""}`}>{signed(p)}</p>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}

/** Before someone new gets payment details, an owner says who they are. */
function Confirm({ title, button, what, fresh, back, send }: { title: string; button: string; what: string; fresh: Draft[]; back: () => void; send: (proof: { current: string; two_step?: string }) => Promise<void> }) {
  useEffect(() => void window.scrollTo({ top: 0 }), [])
  const several = fresh.length > 1
  return (
    <>
      <button type="button" onClick={back} className="-my-2 inline-flex min-h-11 max-w-full cursor-pointer items-center gap-1.5 justify-self-start rounded-md font-medium text-muted hover:text-ink">
        <Back />
        <span className="truncate">{title}</span>
      </button>
      <Heading title={several ? `Send payment details to ${fresh.length} new people?` : "Send payment details to someone new?"} text="They will get a message for every payment that fits this alert, with the name and amount." />
      <Panel>
        <dl>
          {fresh.map((a) => (
            <Fact key={a.key} name={a.kind === "sms" ? "SMS to" : "Email to"}>
              <span className="block">{a.name.trim()}</span>
              {a.address.trim()}
            </Fact>
          ))}
          <Fact name="When">{what.charAt(0).toUpperCase() + what.slice(1)}</Fact>
        </dl>
      </Panel>
      <Panel>
        <div className="p-5">
          <Form
            fields={[{ name: "current", label: "Your password", hint: "It keeps others from sending your payments somewhere else.", type: "password", autoComplete: "current-password", missing: "Enter your password." }]}
            button={button}
            cancel={<button type="button" onClick={back}>Cancel</button>}
            send={send}
          />
        </div>
      </Panel>
    </>
  )
}
