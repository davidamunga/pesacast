import type { MpesaTransaction } from "./types";

// Making a formatter costs much more than using one.
const amounts = new Intl.NumberFormat("en-US", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
const times = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

export function formatAmount(currency: string, amount: number) {
  return `${currency} ${amounts.format(amount)}`;
}

export function formatTime(iso: string) {
  try {
    return times.format(new Date(iso));
  } catch {
    return iso;
  }
}

/** What makes a transaction the same one, as in db.rs and ingest.rs. */
export const transactionKey = ({ ref, time, direction }: Pick<MpesaTransaction, "ref" | "time" | "direction">) =>
  JSON.stringify([ref, time, direction]);

/** The list with [txn] first. One that is already in it, such as after a restart, moves up. */
export function withNewest(list: MpesaTransaction[], txn: MpesaTransaction, max: number) {
  const key = transactionKey(txn);
  return [txn, ...list.filter((other) => transactionKey(other) !== key)].slice(0, max);
}

type Kind = Pick<MpesaTransaction, "direction" | "account">;

/** Whether the balance went up. Only "received" is money from a customer or another person. */
export function isMoneyIn(txn: Kind) {
  return ["received", "deposited", "reversed", "settlement_in"].includes(txn.direction);
}

/** Green for money received, plain for the owner's own money that went somewhere else. */
export function tone(txn: Kind): "success" | "warning" | "error" | "secondary" {
  if (txn.direction === "received") return "success";
  if (txn.direction === "fuliza") return "warning";
  const own = txn.direction === "settlement_out" || (txn.direction === "withdrawn" && txn.account === "till");
  return isMoneyIn(txn) || own ? "secondary" : "error";
}

export const accountLabel = ({ account }: Pick<Kind, "account">) => (account === "till" ? "Till" : "M-PESA");

/** The same words as in the phone app, on the server and in notifications.rs. */
export function directionLabel({ direction: d, account }: Kind) {
  if (account === "till") {
    if (d === "received") return "Till received";
    if (d === "withdrawn") return "Withdrawn from till";
    if (d === "paid") return "Paid from till";
  }
  switch (d) {
    case "deposited": return "Cash deposited";
    case "reversed":  return "Payment reversed";
    case "settlement_in":  return "Settlement in";
    case "settlement_out": return "Settled to head office";
    case "received":  return "Received";
    case "sent":      return "Sent";
    case "paid":      return "Paid";
    case "withdrawn": return "Withdrawn";
    case "airtime":   return "Airtime";
    case "fuliza":    return "Fuliza repayment";
    default:          return d;
  }
}
