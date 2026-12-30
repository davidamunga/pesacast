import { describe, expect, it } from "vitest";
import { accountLabel, directionLabel, isMoneyIn, tone } from "./utils";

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
