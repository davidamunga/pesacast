import { Link } from "@tanstack/react-router"
import type { TillNumber } from "../../api"
import { Line, Panel } from "../../components/frame"
import { Warning } from "../../components/icons"
import { ButtonLink } from "../../components/ui/button"
import { since } from "../../format"
import { silent } from "../../phones"

/** Says that payments may be missing, because an empty list looks the same as a quiet day. */
export function SilentPhones({ business, numbers, opens }: { business: string; numbers: TillNumber[]; opens: boolean }) {
  const all = silent(numbers)
  // A card for each would push the payments off the page.
  if (all.length > 2)
    return (
      <Panel label="Phones">
        <Line wide warn icon={<Warning />} title={`${all.length} phones don’t send payments now`} text="Some payments may be missing here. Check the tills or M-PESA itself.">
          {opens && (
            <ButtonLink look="main" size="small">
              <Link to="/b/$business/numbers" params={{ business }}>See which</Link>
            </ButtonLink>
          )}
        </Line>
      </Panel>
    )
  return all.map((n) => (
    <Panel key={n.id} label={`${n.name}’s phone`}>
      <Line
        wide
        warn
        icon={<Warning />}
        title={n.phone_state?.offline ? `${n.name}’s phone is offline` : `${n.name}’s phone can’t read M-PESA messages`}
        text={`${n.phone_state?.offline ? `Its payments since ${since(n.phone_state.heard_at)} may be missing here.` : "Its new payments don’t show here."} Check the till or M-PESA itself.`}
      >
        {opens && (
          <ButtonLink look="main" size="small">
            <Link to="/b/$business/numbers/$number" params={{ business, number: n.id }}>What to do</Link>
          </ButtonLink>
        )}
      </Line>
    </Panel>
  ))
}
