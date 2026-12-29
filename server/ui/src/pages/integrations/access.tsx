import { useQuery } from "@tanstack/react-query"
import { useState } from "react"
import type { Webhook } from "../../api"
import { CheckRow } from "../../components/ui/checkbox"
import { numbers } from "../../payments"

type Access = Pick<Webhook, "every_number" | "numbers" | "money_out" | "balances">

/** Which payments someone gets. It starts with as little as is useful. */
export function useAccess(now: Access = { every_number: true, numbers: [], money_out: false, balances: false }) {
  return useState<Access>({ every_number: now.every_number, numbers: now.numbers, money_out: now.money_out, balances: now.balances })
}

export function AccessFields({ business, value, set }: { business: string; value: Access; set: (value: Access) => void }) {
  const all = useQuery(numbers(business))
  return (
    <fieldset className="grid">
      <legend className="pb-1 text-sm font-medium">What it gets</legend>
      <CheckRow label="Every number" hint="Also ones you add later" checked={value.every_number} onChange={(every_number) => set({ ...value, every_number })} />
      {!value.every_number && (
        <div role="group" aria-label="Numbers" className="mb-1 ml-[34px] grid border-l border-line pl-4">
          {all.data?.map((n) => (
            <CheckRow
              key={n.id}
              label={n.name}
              checked={value.numbers.includes(n.id)}
              onChange={(on) => set({ ...value, numbers: on ? [...value.numbers, n.id] : value.numbers.filter((id) => id !== n.id) })}
            />
          ))}
          {all.data?.length === 0 && <p className="py-2 text-muted">There are no numbers yet.</p>}
        </div>
      )}
      <CheckRow label="Money going out" hint="Sent, paid and withdrawn, with who got it" checked={value.money_out} onChange={(money_out) => set({ ...value, money_out })} />
      <CheckRow label="Balances" hint="Your M-PESA balance after each payment" checked={value.balances} onChange={(balances) => set({ ...value, balances })} />
    </fieldset>
  )
}
