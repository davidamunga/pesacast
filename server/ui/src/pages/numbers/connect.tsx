import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useEffect, useState, type ReactNode } from "react"
import { ask, type Connection } from "../../api"
import { Act } from "../../components/act"
import { Heading, Line, Panel } from "../../components/frame"
import { Copy, Phone, Rings } from "../../components/icons"
import { Values } from "../../components/once"
import { Qr } from "../../components/qr"
import { Button, ButtonLink } from "../../components/ui/button"
import { oneNumber, useLive } from "../../payments"
import { isOwner } from "../../roles"
import { session } from "../../session"

/**
 * Connects the phone of a number: with a setup link in a QR code, or by hand. The token and secret are
 * only in this page's memory, because the server cannot show them again.
 */
export function Connect({ business, name, to: first }: { business: string; name: string; to: Connection }) {
  useLive(business)
  const [to, setTo] = useState(first)
  const [byHand, setByHand] = useState(false)
  const number = useQuery(oneNumber(business, to.number))
  const you = useQuery(session).data?.person
  const connected = number.data?.waiting === false
  const own = to.address || window.location.origin
  const values = <Values values={[["Address", own + to.path], ["Access token", to.token], ["Signing secret", to.secret]]} />

  if (connected) {
    return (
      <>
        <Heading title={`${name} is connected`} text="Its next payment will show on the Payments page." />
        <Panel>
          <div className="grid justify-items-center gap-5 px-5 py-8 text-green">
            <Rings size={64} />
            <div className="w-full max-w-60">
              <ButtonLink look="main">
                <Link to="/b/$business" params={{ business }}>
                  Go to Payments
                </Link>
              </ButtonLink>
            </div>
          </div>
        </Panel>
      </>
    )
  }
  if (!own.startsWith("https://")) {
    return (
      <>
        <Heading title="Enter this on the phone" text={theOne(name)} />
        <Panel>
          <Steps of={typed} />
          <div className="border-t border-line">{values}</div>
        </Panel>
        <p className="rounded-xl bg-warn-tint px-4 py-3 text-warn">
          Phones only accept an address that starts with https://. {you && isOwner(you) ? <>Add your server’s public address in <Link to="/settings/address" className="font-medium underline underline-offset-2">Settings</Link>, then start this again.</> : "Ask an owner to add your server’s public address in Settings, then start this again."}
        </p>
        <Private />
        <WaitingForPhone />
      </>
    )
  }
  const link = `https://pesacast.com/connect#to=${own}/connect&code=${to.connect_code}`
  return (
    <>
      <Heading title="Scan this with the phone" text={theOne(name)} />
      <Panel>
        <Scan
          key={to.connect_code}
          link={link}
          seconds={to.connect_seconds}
          host={new URL(own).host}
          renew={async () => setTo(await ask("post", "/api/businesses/{business}/numbers/{number}/replace", undefined, { in: { business, number: to.number } }))}
        />
        <div className="border-t border-line">
          <Line icon={<Copy />} title="Can’t scan?" text="Enter an address, token and secret by hand">
            <Button look="plain" size="small" type="button" aria-expanded={byHand} onClick={() => setByHand(!byHand)}>{byHand ? "Hide" : "Show"}</Button>
          </Line>
          {byHand && (
            <div className="border-t border-line">
              <Steps of={typed} />
              <div className="border-t border-line">{values}</div>
            </div>
          )}
        </div>
      </Panel>
      {byHand ? <Private /> : <p className="px-1 text-[13px] text-muted">Don’t send a picture of this code to anyone. Whoever uses it first is connected as {name}.</p>}
      <WaitingForPhone />
    </>
  )
}

const theOne = (name: string) => `The one that gets the M-PESA messages for ${name}.`
const typed = ["Open PesaCast on the phone.", "Go to Destinations, then “Your server”. In the first setup, press “Add your server”.", "Enter these three, then press “Save and send test”."]

/** The code, until it ends. The server knows how long that is, and this counts from when it answered. */
function Scan({ link, seconds, host, renew }: { link: string; seconds: number; host: string; renew: () => Promise<void> }) {
  const [left, setLeft] = useState(seconds)
  useEffect(() => {
    const ends = Date.now() + seconds * 1000
    // By the clock, because a browser slows the timers of a page that is not in front.
    const timer = setInterval(() => setLeft(Math.max(0, Math.ceil((ends - Date.now()) / 1000))), 500)
    return () => clearInterval(timer)
  }, [seconds])
  if (left === 0) {
    return (
      <div className="grid justify-items-center gap-4 px-5 py-8 text-center">
        <p role="status">
          <span className="block font-semibold">This code has ended</span>
          <span className="block text-muted">Nothing was connected.</span>
        </p>
        <div className="w-full max-w-60">
          <Act act={renew}>Make a new code</Act>
        </div>
      </div>
    )
  }
  return (
    <>
      <div className="grid gap-3 px-5 pt-5">
        <Qr text={link} says="Setup link to scan with the phone" size={248} />
        <p className="text-center text-muted">
          Works once, for the next <span role="timer" className="font-semibold text-ink tabular-nums">{Math.floor(left / 60)}:{String(left % 60).padStart(2, "0")}</span>
        </p>
      </div>
      <Steps of={["Open the camera on the phone and point it at the code.", <>Check that it says <b key="host" className="font-semibold wrap-anywhere">{host}</b>, then press Connect.</>]} />
      <div className="border-t border-line">
        <Line icon={<Phone />} title="On that phone now?" text="Open the setup link here instead">
          <ButtonLink size="small">
            <a href={link} target="_blank" rel="noreferrer">Open</a>
          </ButtonLink>
        </Line>
      </div>
    </>
  )
}

const Steps = ({ of }: { of: ReactNode[] }) => (
  <ol className="grid gap-3 p-5">
    {of.map((step, i) => (
      <li key={i} className="flex items-center gap-3">
        <span aria-hidden className="grid size-7 flex-none place-items-center rounded-full bg-fill text-[13px] font-semibold">
          {i + 1}
        </span>
        <span className="min-w-0">{step}</span>
      </li>
    ))}
  </ol>
)

const Private = () => <p className="px-1 text-[13px] text-muted">These are shown only now. Keep them private: anyone who has them can make false payments show up here.</p>

const WaitingForPhone = () => (
  <Panel>
    <div role="status" className="flex items-center gap-4 p-4">
      <span className="grid size-11 flex-none place-items-center rounded-xl bg-tint text-green">
        <Rings size={26} waiting />
      </span>
      <span>
        <span className="block font-semibold">Waiting for the phone…</span>
        <span className="block text-[13px] text-muted">This page changes when its test arrives.</span>
      </span>
    </div>
  </Panel>
)

/** Shown before the secrets are made: whoever leaves to install the app would lose them. */
export function GetApp() {
  return (
    <p className="px-1 text-muted">
      No PesaCast on that phone yet?{" "}
      <a href="https://pesacast.com/docs/phone" target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
        Get the Android app
      </a>{" "}
      first.
    </p>
  )
}

export const onThePhone = "You connect it by scanning a code, or by opening this page on it."
