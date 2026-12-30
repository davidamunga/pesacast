import { accountName, money } from "../format"

/**
 * What each account received. They are never added, because money can go from the till to M-PESA.
 * `named` is for a list in which any line has a till: then M-PESA needs its name too.
 */
export function Both({ till, mpesa, named }: { till: number; mpesa: number; named: boolean }) {
  const some = [["till", till], ["mpesa", mpesa]] as const
  const shown = some.filter(([, sum]) => sum)
  if (shown.length === 0) return <span className="font-semibold">0</span>
  return (
    <span className="grid text-right font-semibold">
      {shown.map(([account, sum]) => (
        <span key={account}>
          {(named || account === "till") && <span className="text-[13px] font-normal text-muted">{accountName(account)} </span>}
          {money(sum)}
        </span>
      ))}
    </span>
  )
}
