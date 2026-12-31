import type { Person } from "./api"

export type Role = Person["role"]

// What each may do is decided by the server, in internal/api/roles.go. These only keep the pages
// from offering what it would refuse.
export const roles: readonly { value: Role; name: string; hint: string; joins: string }[] = [
  { value: "owner", name: "Owner", hint: "Everything on this server, staff and settings too", joins: "You’ll be an owner, with access to everything." },
  { value: "manager", name: "Manager", hint: "Everything Finance sees, and can change numbers and phones", joins: "You’ll see payments and totals, and look after its numbers." },
  { value: "finance", name: "Finance", hint: "Payments, totals, money out, balances and exports", joins: "You’ll see payments, totals and exports." },
  { value: "viewer", name: "Viewer", hint: "Payments that came in over the last 7 days. No totals", joins: "You’ll see payments as they arrive, for the last 7 days." },
]

export const role = (value: Role) => roles.find((r) => r.value === value)!

export const isOwner = (p: Person) => p.role === "owner"
export const runsNumbers = (p: Person) => p.role === "owner" || p.role === "manager"
export const seesFigures = (p: Person) => runsNumbers(p) || p.role === "finance"
