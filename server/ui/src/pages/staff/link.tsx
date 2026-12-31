import { Link } from "@tanstack/react-router"
import { useState } from "react"
import type { MadeLink } from "../../api"
import { CopyButton } from "../../components/copy"
import { Fact, Heading, Panel, Warn } from "../../components/frame"
import { Button, ButtonLink } from "../../components/ui/button"
import { firstName, until } from "../../format"

/** A link to pass on by hand. It is only in this page's memory: the server cannot show it again. */
export function PassOn({ to, link, gives }: { to: string; link: MadeLink; gives: string }) {
  const url = (link.address || window.location.origin) + link.path
  const [problem, setProblem] = useState("")
  return (
    <>
      <Heading title={`Send this link to ${firstName(to)}`} text="Use a chat only the two of you can read, like WhatsApp." />
      <Panel>
        <div className="px-5 py-3">
          <div className="flex items-center justify-between gap-4 text-[13px] text-muted">
            Link
            <CopyButton what="link" text={url} />
          </div>
          <p className="font-mono text-sm font-medium wrap-anywhere select-all">{url}</p>
        </div>
        <dl className="border-t border-line">
          <Fact name="Works until">{until(link.ends_at)}</Fact>
          <Fact name="Gives">{gives}</Fact>
        </dl>
      </Panel>
      <Warn>This link is shown only now. It works once, for whoever uses it first.</Warn>
      <p role="alert" className="px-1 text-sm text-bad empty:hidden">{problem}</p>
      <div className="flex flex-wrap gap-2.5 *:w-auto *:min-w-24">
        {/* Phones have it, and some computers. */}
        {"share" in navigator && (
          <Button
            onClick={async () => {
              setProblem("")
              // Closing the list of apps is not a problem.
              await navigator.share({ url }).catch((e: unknown) => !(e instanceof DOMException && e.name === "AbortError") && setProblem("Sharing did not work. Copy the link instead."))
            }}
          >
            Share
          </Button>
        )}
        <ButtonLink look="raised">
          <Link to="/settings/staff">Done</Link>
        </ButtonLink>
      </div>
    </>
  )
}
