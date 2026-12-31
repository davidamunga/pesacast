import { useQuery } from "@tanstack/react-query"
import { useState } from "react"
import type { Business, Share } from "../../api"
import { Warn } from "../../components/frame"
import { CheckRow } from "../../components/ui/checkbox"
import { RadioRows } from "../../components/ui/radio"
import { numbers } from "../../payments"
import { roles, type Role } from "../../roles"

type Shared = { id: string; every_number: boolean; numbers: string[] }
export type Access = { role: Role; businesses: Shared[] }

/** It starts with as little as is useful. With one business there is nothing to choose. */
export function useAccess(all: Business[], now?: { role: Role; businesses: Share[] }) {
  return useState<Access>(() => ({
    role: now?.role ?? "viewer",
    businesses: now?.businesses.length ? now.businesses.map(({ id, every_number, numbers }) => ({ id, every_number, numbers })) : all.length === 1 ? all.map((b) => ({ id: b.id, every_number: true, numbers: [] })) : [],
  }))
}

/** What is sent: an owner sees everything, so nothing is chosen for one. */
export const given = ({ role, businesses }: Access) => ({ role, businesses: role === "owner" ? [] : businesses })

export function AccessFields({ all, value, set, problem }: { all: Business[]; value: Access; set: (value: Access) => void; problem?: string }) {
  const change = (id: string, to?: Shared) => set({ ...value, businesses: all.flatMap((b) => (b.id === id ? (to ? [to] : []) : value.businesses.filter((s) => s.id === b.id))) })
  return (
    <>
      <RadioRows label="Role" items={roles} value={value.role} onPick={(role) => set({ ...value, role })} />
      {value.role === "owner" ? (
        <Warn>An owner can do everything you can, and can also remove you.</Warn>
      ) : (
        <fieldset className="grid">
          <legend className="pb-1 text-sm font-medium">Businesses</legend>
          {all.map((b) => {
            const now = value.businesses.find((s) => s.id === b.id)
            return (
              <div key={b.id}>
                <CheckRow label={b.name} checked={!!now} onChange={(on) => change(b.id, on ? { id: b.id, every_number: true, numbers: [] } : undefined)} />
                {now && <Numbers business={b} value={now} set={(to) => change(b.id, to)} />}
              </div>
            )
          })}
          <p role="alert" className="text-sm text-bad empty:hidden">{problem}</p>
        </fieldset>
      )}
    </>
  )
}

function Numbers({ business, value, set }: { business: Business; value: Shared; set: (value: Shared) => void }) {
  const all = useQuery(numbers(business.id))
  return (
    <div role="group" aria-label={`Numbers of ${business.name}`} className="mb-1 ml-[34px] grid border-l border-line pl-4">
      <CheckRow label="Every number" hint="Also ones you add later" checked={value.every_number} onChange={(every_number) => set({ ...value, every_number })} />
      {!value.every_number &&
        all.data?.map((n) => (
          <CheckRow
            key={n.id}
            label={n.name}
            checked={value.numbers.includes(n.id)}
            onChange={(on) => set({ ...value, numbers: on ? [...value.numbers, n.id] : value.numbers.filter((id) => id !== n.id) })}
          />
        ))}
      {!value.every_number && all.data?.length === 0 && <p className="py-2 text-muted">There are no numbers yet.</p>}
      {!value.every_number && all.error && <p role="alert" className="py-2 text-sm text-bad">The numbers could not be shown. Try again in a moment.</p>}
    </div>
  )
}
