import { coming, earlier, type Payment } from "../payments"
import { choose } from "./tabs"

const demo = document.querySelector<HTMLElement>("[data-demo]")!
const find = <T extends Element>(what: string) => demo.querySelector<T>(what)!
const button = find<HTMLButtonElement>("[data-next]")
const list = find<HTMLElement>("[data-list]")
const panels = [...demo.querySelectorAll<HTMLElement>(".panel")]
let now = 0

choose(find(".tab-list"), (chosen) => panels.forEach((p, i) => (p.hidden = i !== chosen)))

function show(p: Payment) {
  const fields: Record<string, string> = { ...p, plain: p.amount.replace(",", "") }
  demo.querySelectorAll<HTMLElement>("[data-show]").forEach((e) => (e.textContent = fields[e.dataset.show!]))

  const arrived = coming.slice(0, now + 1).reverse().map((c) => ({ ...c, amount: `+${c.amount}` }))
  const rows = [...arrived, ...earlier].slice(0, 4)
  list.querySelectorAll("li").forEach((li, i) => {
    const row = rows[i]
    const [name, amount] = [li.querySelector("span")!, li.querySelector("b")!]
    name.firstChild!.textContent = row.name
    name.querySelector("small")!.textContent = `${row.code} at ${row.time}`
    amount.textContent = row.amount
    amount.className = row.amount.startsWith("+") ? "" : "out"
  })

  demo.querySelectorAll<HTMLElement>("[data-arrive]").forEach((e) => {
    e.classList.remove("arrive")
    void e.offsetWidth // so that it plays again
    e.classList.add("arrive")
  })
}

button.addEventListener("click", () => {
  const again = now === coming.length - 1
  now = again ? 0 : now + 1
  const p = coming[now]
  show(p)
  button.textContent = now === coming.length - 1 ? "Start again" : "Show another payment"
  find("[data-said]").textContent = again ? "Started again" : `New payment: KES ${p.amount} from ${p.name}`
})
