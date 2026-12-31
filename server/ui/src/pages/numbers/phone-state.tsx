import { Fact, Line, Lines, Panel, Part, Warn } from "../../components/frame"
import { ago, count, lastContact, since } from "../../format"
import { batteryLow, phoneTrouble, type PhoneState } from "../../phones"

const steps = [
  ["Charge the phone and turn it on", "PesaCast starts again by itself."],
  ["Check that it has internet", "Open any website on it."],
  ["Open PesaCast on it", "It says what is wrong, if anything still is."],
] as const

/** What is wrong with a number's phone, and how to fix it. */
export function PhoneTrouble({ phone: p }: { phone: PhoneState }) {
  switch (phoneTrouble(p)) {
    case "offline":
      return (
        <>
          <Warn>
            The phone is offline since {since(p.heard_at)}. {batteryLow(p) ? `Its battery was at ${p.battery}% and not charging, so it may be off.` : "It may be off, or without internet."}
          </Warn>
          <Part title="What to do">
            <Lines>
              {steps.map(([title, text], i) => (
                <li key={title}>
                  <Line icon={<span className="font-semibold">{i + 1}</span>} title={title} text={text} />
                </li>
              ))}
            </Lines>
          </Part>
        </>
      )
    case "messages":
      return <Warn>The phone can’t read M-PESA messages, so its payments don’t arrive. Open PesaCast on it and allow SMS.</Warn>
    case "battery":
      return <Warn>The phone’s battery is at {p.battery}% and it isn’t charging. Charge it before it turns off.</Warn>
  }
}

/** What the phone last said about itself. */
export function PhoneFacts({ phone: p }: { phone: PhoneState }) {
  return (
    <Part title="Phone">
      <Panel>
        <dl>
          <Fact name="Last contact"><span className="inline-block first-letter:uppercase">{p.offline ? lastContact(p.heard_at) : ago(p.heard_at)}</span></Fact>
          {p.battery !== undefined && <Fact name={p.offline ? "Battery then" : "Battery"}>{p.battery}%{p.charging ? ", charging" : ""}</Fact>}
          <Fact name="Reads M-PESA messages">{p.reads_messages ? "Yes" : "No"}</Fact>
          <Fact name="Waiting to be sent">{count(p.unsent, "payment")}</Fact>
          {p.app_version && <Fact name="PesaCast version">{p.app_version}</Fact>}
        </dl>
      </Panel>
      <p className="px-1 text-[13px] text-muted">
        {p.offline
          ? "When the phone is back, it sends the payments it saw. Messages that arrive while it is off come once it has signal again."
          : "The phone makes contact every 15 minutes, also when no payment arrives."}
      </p>
    </Part>
  )
}
