import type { ComponentProps, ReactNode } from "react"
import type { SessionChatResponse } from "../../generated/server"
import { WorkingCard } from "./WorkingCard"
import type { WorkingStep } from "./WorkingRow"

/** A composer works out `working` and builds Stop, which shares its write state; the page supplies the rest. */
export type WorkingCardSlot = (turn: { working: boolean; stop: ReactNode }) => ReactNode

export function workingCardSlot(
  sessionId: string,
  {
    step,
    activity,
    waiting,
  }: {
    /** The step the card names while Working. */
    step?: WorkingStep
    /** The card's tasks; left out where the page already reports them. */
    activity?: Pick<SessionChatResponse, "tasks" | "current" | "others">
    /** The card's waiting state, from `waitingOf`. */
    waiting?: ComponentProps<typeof WorkingCard>["waiting"]
  } = {},
): WorkingCardSlot {
  return ({ working, stop }) => (
    <WorkingCard
      sessionId={sessionId}
      working={working ? (step ?? {}) : undefined}
      tasks={activity?.tasks}
      current={activity?.current}
      others={activity?.others}
      waiting={waiting}
      action={working && stop}
    />
  )
}
