import { CopyButton } from "./copy"
import { Panel } from "./frame"

/** Values that the server shows only now. */
export function Once({ values }: { values: [label: string, value: string][] }) {
  return (
    <Panel>
      <Values values={values} />
    </Panel>
  )
}

export function Values({ values }: { values: [label: string, value: string][] }) {
  return (
    <dl>
      {values.map(([label, value]) => (
        <div key={label} className="border-t border-line px-5 py-3 first:border-t-0">
          <dt className="flex items-center justify-between gap-4 text-[13px] text-muted">
            {label}
            <CopyButton what={label.toLowerCase()} text={value} />
          </dt>
          <dd className="font-mono text-sm font-medium wrap-anywhere select-all">{value}</dd>
        </div>
      ))}
    </dl>
  )
}
