import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { Connection } from "../../api"
import { Heading, Panel } from "../../components/frame"
import { Rings } from "../../components/icons"
import { Values } from "../../components/once"
import { ButtonLink } from "../../components/ui/button"
import { oneNumber, useLive } from "../../payments"
import { isOwner } from "../../roles"
import { session } from "../../session"

/** What to enter on the phone. It is only in this page's memory: the server cannot show it again. */
export function Connect({ business, name, to }: { business: string; name: string; to: Connection }) {
  useLive(business)
  const number = useQuery(oneNumber(business, to.number))
  const you = useQuery(session).data?.person
  const connected = number.data?.waiting === false
  const address = (to.address || window.location.origin) + to.path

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
  return (
    <>
      <Heading title="Enter this on the phone" text={`The one that gets the M-PESA messages for ${name}.`} />
      <Panel>
        <ol className="grid gap-3 p-5">
          {["Open PesaCast on the phone.", "Go to Destinations, then “Your server”. In the first setup, press “Add your server”.", "Enter these three, then press “Save and send test”."].map((step, i) => (
            <li key={step} className="flex items-center gap-3">
              <span aria-hidden className="grid size-7 flex-none place-items-center rounded-full bg-fill text-[13px] font-semibold">
                {i + 1}
              </span>
              {step}
            </li>
          ))}
        </ol>
        <div className="border-t border-line">
          <Values values={[["Address", address], ["Access token", to.token], ["Signing secret", to.secret]]} />
        </div>
      </Panel>
      {!address.startsWith("https://") && (
        <p className="rounded-xl bg-warn-tint px-4 py-3 text-warn">
          Phones only accept an address that starts with https://. {you && isOwner(you) ? <>Add your server’s public address in <Link to="/settings/address" className="font-medium underline underline-offset-2">Settings</Link>, then start this again.</> : "Ask an owner to add your server’s public address in Settings, then start this again."}
        </p>
      )}
      <p className="px-1 text-[13px] text-muted">These are shown only now. Keep them private: anyone who has them can make false payments show up here.</p>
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
    </>
  )
}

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

export const onThePhone = "Easiest on that phone itself: open this page there, so you can copy instead of type."
