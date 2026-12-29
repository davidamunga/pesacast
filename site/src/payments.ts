// Invented payments for the demo. They match the ones in the picture of the server further down.
export interface Payment { name: string; code: string; amount: string; time: string; balance: string; total: string }

export const coming: Payment[] = [
  { name: "MARY ATIENO", code: "TLT8J7R2WE", amount: "3,200", time: "8:12 PM", balance: "10,650", total: "5,690" },
  { name: "BRIAN OTIENO", code: "TLT8K1X9PD", amount: "350", time: "8:24 PM", balance: "11,000", total: "6,040" },
  { name: "GRACE ACHIENG", code: "TLT8K2M4QA", amount: "1,200", time: "8:31 PM", balance: "12,200", total: "7,240" },
];

export const earlier = [
  { name: "FAITH WANJIKU", code: "TLT8J4B8ZN", amount: "+640", time: "7:59 PM" },
  { name: "KPLC PREPAID", code: "TLT8H9C3VK", amount: "−2,000", time: "7:51 PM" },
  { name: "PETER KAMAU", code: "TLT8H2L6TS", amount: "+1,850", time: "7:40 PM" },
];
