import { useState } from "react"
import { Refusal } from "../api"
import { Button } from "./ui/button"
import type { ComponentProps } from "react"

/** A button that does something, waits for it, and says it if that failed. */
export function Act({ act, ...props }: Omit<ComponentProps<typeof Button>, "onClick" | "type"> & { act: () => Promise<unknown> }) {
  const [problem, setProblem] = useState("")
  return (
    <>
      <Button
        {...props}
        type="button"
        pendingAnnouncement="One moment"
        onClick={async () => {
          setProblem("")
          try {
            await act()
          } catch (error) {
            setProblem(error instanceof Refusal ? error.message : "Something went wrong. Try again.")
          }
        }}
      />
      <p role="alert" className="basis-full text-sm text-bad empty:hidden">
        {problem}
      </p>
    </>
  )
}
