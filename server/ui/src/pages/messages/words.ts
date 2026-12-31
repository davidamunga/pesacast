import type { EmailSettings, Refused, SMSSettings, Tried } from "../../api"

type Why = Pick<Tried, "problem" | "status">
type Said = { field?: Refused["field"]; message: string }

const code = (status?: number) => (status ? ` (code ${status})` : "")

/** What went wrong with an email, and which field is most likely the reason. */
export function whyNoEmail({ problem, status = 0 }: Why): Said {
  switch (problem) {
    case "sign_in":
      return status ? { field: "password", message: `Your provider refused the username or password${code(status)}. It may want an app password.` } : { field: "username", message: "This provider has no way to sign in that PesaCast knows." }
    case "name":
      return { field: "host", message: "There is no server with this name. Check it for typing mistakes." }
    case "timeout":
    case "unreachable":
      return { field: "host", message: "It could not be reached. Check the name and the port." }
    case "certificate":
      return { field: "host", message: "Its certificate is not valid for this name." }
    case "not_allowed":
      return { field: "host", message: "This is on a private network, which this server does not allow." }
    case "insecure":
      return { field: "host", message: "It offers no encryption on this port. Try port 465." }
    case "message":
      return { field: "to", message: "An email can’t be sent to this address." }
    case "refused":
      return status >= 500 ? { field: "from", message: `Your provider refused the message${code(status)}. It may not let this account send from this address.` } : { message: `Your provider can’t take the message now${code(status)}. Try again in a few minutes.` }
    case "no_receipt":
      return { message: "The connection broke before your provider said that it has the message. See if it arrived, then try again." }
  }
  return { message: "The email could not be sent. Try again." }
}

/** The same for an SMS. */
export function whyNoSMS({ problem, status = 0 }: Why, s: Pick<SMSSettings, "sign_in">): Said {
  switch (problem) {
    case "sign_in":
      return s.sign_in === "key"
        ? { field: "key", message: `Your provider refused this key${code(status)}. Copy it again from your account there.` }
        : { field: "password", message: `Your provider refused the username or password${code(status)}.` }
    case "name":
      return { field: "url", message: "There is no website with this name. Check it for typing mistakes." }
    case "timeout":
    case "unreachable":
      return { field: "url", message: "It could not be reached. Check the address." }
    case "certificate":
      return { field: "url", message: "Its HTTPS certificate is not valid." }
    case "not_allowed":
      return { field: "url", message: "This is on a private network, which this server does not allow." }
    case "message":
      return { field: "to", message: "Your provider can’t get this number the way you chose to write numbers." }
    case "refused":
      if (status < 300) return { message: "Your provider answered, but did not accept the message. Check the sender name, and your credit there." }
      if (status < 400) return { field: "url", message: `It answered with a redirect${code(status)}. Enter the address that it leads to.` }
      if (status === 404 || status === 405) return { field: "url", message: `Your provider takes no messages at this address${code(status)}.` }
      if (status === 429 || status === 503) return { message: `Your provider can’t take the message now${code(status)}. Try again in a few minutes.` }
      return { field: "body", message: `Your provider did not accept this${code(status)}. Compare it with the example in its guide.` }
    case "no_receipt":
      if (status >= 500) return { message: `Your provider had a problem of its own${code(status)}. The SMS may still have gone out.` }
      if (status) return { field: "success_field", message: "Its answer has no such value. The SMS may still have gone out." }
      return { message: "The connection broke before your provider answered. The SMS may still have gone out." }
  }
  return { message: "The SMS could not be sent. Try again." }
}

/** What needs a look, in a few words. */
export function trouble(p: Pick<EmailSettings, "paused" | "problem">) {
  if (p.paused) return "Paused since a backup was put back"
  if (p.problem) return "The last test failed"
}

export function nearLimit({ sent_today, daily_limit }: Pick<SMSSettings, "sent_today" | "daily_limit">) {
  if (sent_today >= daily_limit) return `Today’s limit of ${daily_limit.toLocaleString("en-US")} is reached`
  if (sent_today >= daily_limit * 0.8) return `${sent_today.toLocaleString("en-US")} of ${daily_limit.toLocaleString("en-US")} sent today`
}
