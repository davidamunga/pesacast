import { encode } from "uqr"

/** Always black on white: many apps cannot read it the other way round. */
export function Qr({ text, says, size = 216 }: { text: string; says: string; size?: number }) {
  const { size: cells, data } = encode(text, { ecc: "M", border: 2 })
  const path = data.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join("")
  return (
    <svg role="img" aria-label={says} width={size} height={size} viewBox={`0 0 ${cells} ${cells}`} shapeRendering="crispEdges" className="justify-self-center rounded-xl bg-white shadow-[0_0_0_1px_rgb(0_0_0/0.08)]">
      <path d={path} fill="#000" />
    </svg>
  )
}
