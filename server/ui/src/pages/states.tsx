import { Link } from "@tanstack/react-router"
import { Refusal } from "../api"
import { Card } from "../components/page"
import { Button, ButtonLink } from "../components/ui/button"
import logo from "../logo.png"

/** Shown only if the answer takes a while, so that a quick one does not flash. */
export function Waiting() {
  return (
    <div role="status" aria-label="Loading" className="grid min-h-dvh place-content-center">
      <img src={logo} alt="" width={72} height={72} className="wait" />
    </div>
  )
}

export function CannotReach({ error, again }: { error: unknown; again: () => void }) {
  return (
    <Card title="Something is wrong" text={error instanceof Refusal ? error.message : "The page could not be shown."}>
      <Button onClick={again}>Try again</Button>
    </Card>
  )
}

export function NeedsHttps() {
  return (
    <Card title="PesaCast needs HTTPS" text="Open it at an address that starts with https://. Without it, others on the network could read your password." />
  )
}

export function NotFound() {
  return (
    <Card title="This page does not exist">
      <ButtonLink>
        <Link to="/">Go to PesaCast</Link>
      </ButtonLink>
    </Card>
  )
}

export function NotYours() {
  return (
    <Card title="You can’t open this page" text="Ask an owner if you need it.">
      <ButtonLink>
        <Link to="/">Go to PesaCast</Link>
      </ButtonLink>
    </Card>
  )
}

/** The same, for one part of a page. */
export function Trouble({ error, again }: { error: unknown; again: () => void }) {
  return (
    <div role="alert" className="grid gap-4 rounded-2xl bg-card p-5 shadow-card">
      <p>{error instanceof Refusal ? error.message : "This could not be shown."}</p>
      <div className="flex sm:[&>*]:w-auto">
        <Button look="plain" onClick={again}>
          Try again
        </Button>
      </div>
    </div>
  )
}
