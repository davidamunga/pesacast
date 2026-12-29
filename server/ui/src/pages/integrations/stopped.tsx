import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Warn } from "../../components/frame"
import { integrations } from "../../payments"

/** On the Payments page, because nobody looks at Integrations when orders stop being marked as paid. */
export function StoppedWebhooks({ business }: { business: string }) {
  const all = useQuery(integrations(business))
  return all.data?.webhooks
    .filter((w) => w.paused === "refused" || w.paused === "gave_up" || w.paused === "restored")
    .map((w) => (
      <Warn key={w.id}>
        {w.name} no longer gets your payments.{" "}
        <Link to="/b/$business/integrations/webhooks/$webhook" params={{ business, webhook: w.id }} className="font-medium underline underline-offset-2">
          See why
        </Link>
      </Warn>
    ))
}
