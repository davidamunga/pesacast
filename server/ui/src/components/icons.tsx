import type { ReactNode } from "react"

function Icon({ size = 18, children }: { size?: number; children: ReactNode }) {
  return (
    <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" className="flex-none">
      {children}
    </svg>
  )
}

export const Find = () => <Icon size={20}><circle cx="11" cy="11" r="7" /><path d="m20 20-4-4" /></Icon>
export const Close = () => <Icon><path d="M18 6 6 18M6 6l12 12" /></Icon>
export const Check = ({ size }: { size?: number }) => <Icon size={size}><path d="M20 6 9 17l-5-5" /></Icon>
export const Choose = () => <Icon size={14}><path d="m7 15 5 5 5-5M7 9l5-5 5 5" /></Icon>
export const Save = () => <Icon size={17}><path d="M12 4v11M7.5 11l4.5 4.5 4.5-4.5M5 20h14" /></Icon>
export const Back = () => <Icon size={16}><path d="M19 12H5M11 6l-6 6 6 6" /></Icon>
export const Copy = () => <Icon size={16}><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h8" /></Icon>
export const Again = () => <Icon size={20}><path d="M20 11a8 8 0 0 0-14.5-3.5L3 10M3 4v6h6M4 13a8 8 0 0 0 14.5 3.5L21 14M21 20v-6h-6" /></Icon>

export const Money = () => <Icon><rect x="3" y="6" width="18" height="13" rx="2.5" /><path d="M3 11h18M7 15h3" /></Icon>
export const Phone = () => <Icon><rect x="7" y="3" width="10" height="18" rx="2.5" /><path d="M11 17.5h2" /></Icon>
export const Battery = () => <Icon><rect x="3" y="7.5" width="15.5" height="9" rx="2.5" /><path d="M21.5 11v2M6.5 11v2" /></Icon>
export const Computer = () => <Icon><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M9 20h6M12 16v4" /></Icon>
export const Shop = () => <Icon><path d="M4 9.5 5.5 4h13L20 9.5M5 12v8h14v-8M4 9.5a2.7 2.7 0 0 0 5.3 0 2.7 2.7 0 0 0 5.4 0 2.7 2.7 0 0 0 5.3 0ZM10 20v-4h4v4" /></Icon>
export const Plus = () => <Icon><path d="M12 5v14M5 12h14" /></Icon>
export const Next = () => <Icon size={16}><path d="m9 6 6 6-6 6" /></Icon>
export const Pencil = () => <Icon><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16zM13.5 6.5l4 4" /></Icon>
export const Bin = () => <Icon><path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5" /></Icon>
export const People = () => <Icon><circle cx="9" cy="8" r="3.5" /><path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 4.8a3.5 3.5 0 0 1 0 6.4M18 14.2a6.5 6.5 0 0 1 3.5 5.8" /></Icon>
export const Eye = () => <Icon><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" /><circle cx="12" cy="12" r="2.8" /></Icon>
export const Mail = () => <Icon><rect x="3" y="5" width="18" height="14" rx="2.5" /><path d="m4 7.5 8 6 8-6" /></Icon>
export const Message = () => <Icon><path d="M4 5h16v11H10l-4 4v-4H4z" /></Icon>
export const Down = () => <Icon size={16}><path d="m6 9 6 6 6-6" /></Icon>
export const Lock = () => <Icon><rect x="5" y="11" width="14" height="9" rx="2.5" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></Icon>
export const Shield = () => <Icon><path d="M12 3.5 5 6v5.5c0 4.3 2.9 7.7 7 9 4.1-1.3 7-4.7 7-9V6z" /><path d="m9 12 2.2 2.2L15.3 10" /></Icon>
export const Stop = () => <Icon><circle cx="12" cy="12" r="8.5" /><path d="m6 6 12 12" /></Icon>
export const Globe = () => <Icon><circle cx="12" cy="12" r="8.5" /><path d="M3.5 12h17M12 3.5c5 5 5 12 0 17M12 3.5c-5 5-5 12 0 17" /></Icon>
export const History = () => <Icon><circle cx="12" cy="12" r="8.5" /><path d="M12 7v5l3 2" /></Icon>
export const Bell = () => <Icon><path d="M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 1.5h-15zM10 21h4" /></Icon>
export const Gear = () => <Icon><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></Icon>
export const Send = () => <Icon><path d="M20 4 10.5 13.5M20 4l-6 16-3.5-6.5L4 10z" /></Icon>
export const KeyIcon = () => <Icon><circle cx="8" cy="15.5" r="4" /><path d="m11 12.5 8.5-8.5M16 7.5l3 3" /></Icon>
export const Plug = () => <Icon><path d="M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4" /></Icon>
export const Pause = () => <Icon><path d="M9 6v12M15 6v12" /></Icon>
export const Warning = () => <Icon><path d="M12 4 2.8 19.5h18.4zM12 10v4M12 17v.01" /></Icon>

/** The rings of the logo. */
export function Rings({ size = 32, waiting }: { size?: number; waiting?: boolean }) {
  return (
    <svg aria-hidden="true" data-waiting={waiting || undefined} width={size} height={size} viewBox="3 3 42 42" fill="none" stroke="currentColor" strokeWidth={4.4} strokeLinecap="round" className="rings flex-none">
      <circle cx="24" cy="24" r="4" fill="currentColor" stroke="none" />
      <path d="M18 32A10 10 0 1 1 30 32" />
      <path d="M13.2 38.4A18 18 0 1 1 34.8 38.4" />
    </svg>
  )
}
