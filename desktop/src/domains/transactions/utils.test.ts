import { describe, expect, it } from "vitest";
import type { MpesaTransaction } from "./types";
import { accountLabel, directionLabel, formatAmount, formatTime, isMoneyIn, tone, transactionKey, withNewest } from "./utils";

const till = (direction: string) => ({ direction, account: "till" }) as Parameters<typeof tone>[0];
const mpesa = (direction: string) => ({ direction }) as Parameters<typeof tone>[0];

describe("a payment in words and colour", () => {
  it("is green only for money received", () => {
    expect([till("received"), mpesa("received")].map(tone)).toEqual(["success", "success"]);
    expect(["deposited", "reversed", "settlement_in"].map((d) => tone(till(d)))).toEqual(["secondary", "secondary", "secondary"]);
  });

  it("does not show the owner's own money as spending", () => {
    expect(tone(till("withdrawn"))).toBe("secondary");
    expect(tone(till("settlement_out"))).toBe("secondary");
    expect(tone(mpesa("withdrawn"))).toBe("error");
    expect(isMoneyIn(till("withdrawn"))).toBe(false);
  });

  it("names the account", () => {
    expect(directionLabel(till("withdrawn"))).toBe("Withdrawn from till");
    expect(directionLabel(till("settlement_in"))).toBe("Settlement in");
    expect([till("settlement_in"), mpesa("sent")].map(accountLabel)).toEqual(["Till", "M-PESA"]);
  });
});

describe("the list of payments", () => {
  const txn = (ref: string, direction = "received") =>
    ({ ref, direction, time: "2026-12-31T10:00:00+03:00", amount: 1 }) as MpesaTransaction;

  it("puts the newest first and keeps to the limit", () => {
    expect(withNewest([txn("B"), txn("A")], txn("C"), 2).map((t) => t.ref)).toEqual(["C", "B"]);
  });

  it("has a payment once when it arrives again, so that every row has its own key", () => {
    const list = withNewest([txn("B"), txn("A")], txn("A"), 100);
    expect(list.map((t) => t.ref)).toEqual(["A", "B"]);
    expect(new Set(list.map(transactionKey)).size).toBe(list.length);
  });

  it("keeps two messages about a till that differ only in direction", () => {
    expect(withNewest([txn("A")], txn("A", "settlement_out"), 100)).toHaveLength(2);
  });

  it("writes amounts with two decimals and leaves a broken time as it is", () => {
    expect(formatAmount("KES", 1234.5)).toBe("KES 1,234.50");
    expect(formatTime("not a time")).toBe("not a time");
  });
});
