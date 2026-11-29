import { Box, Text } from "@chakra-ui/react"
import { ActionAnswer, type TicketDetail } from "../generated/server"
import { answeredView, hasOpenQuestion, type Sent } from "./answer"
import { AskedCard } from "./AskedCard"
import { PermissionCard } from "./PermissionCard"
import { canCancel, isRecoverAction } from "./recover"
import { RecoveryActions } from "./RecoveryActions"
import { TaskCard } from "./TaskCard"
import { AgentNotes, EarlierRounds, TicketReading } from "./TicketReading"

/** Whether anything on the page asks a person to act, or shows what they just did. */
export function needsActionCard(detail: TicketDetail, sent: Sent | null): boolean {
  return (
    !!detail.error_reason ||
    hasOpenQuestion(detail) ||
    detail.answered ||
    !!detail.permission ||
    !!detail.pause_text ||
    !!detail.task ||
    detail.actions.includes(ActionAnswer) ||
    detail.actions.some(isRecoverAction) ||
    canCancel(detail) ||
    !!detail.run_finishing ||
    !!sent
  )
}

const cardProps = {
  role: "group",
  "aria-label": "Action card",
  mt: "4",
  p: "3",
  borderWidth: "1px",
  borderColor: "border",
  rounded: "box",
  bg: "surface.raised",
} as const

const frameless = { role: "group", "aria-label": "Action card", mt: "4" } as const

// Everything the page asks a person to act on, right under the header. The old rounds live here
// only, so a ticket nobody needs to act on shows no old questions.
export function ActionCard({
  detail,
  sent,
  refetch,
  onShowScreen,
}: {
  detail: TicketDetail
  sent: Sent | null
  refetch: () => void
  onShowScreen: () => void
}) {
  if (!needsActionCard(detail, sent)) return null

  // A broken ticket has nothing to answer or resume, and the parser error is the only file text
  // shown. A One-off among them can still be cancelled.
  if (detail.error_reason) {
    return (
      <Box {...cardProps}>
        <Text color="tone.deadlocked.fg" whiteSpace="pre-wrap">
          {detail.error_reason}
        </Text>
        {detail.parse_error && (
          <Text
            color="tone.deadlocked.fg"
            mt="2"
            fontFamily="mono"
            fontSize="sm"
            whiteSpace="pre-wrap"
          >
            {detail.parse_error}
          </Text>
        )}
        {detail.path && (
          <Text mt="2" color="text.muted" fontFamily="mono" fontSize="sm" wordBreak="break-all">
            {detail.path}
          </Text>
        )}
        {canCancel(detail) && (
          <RecoveryActions detail={detail} onDone={refetch} onStale={refetch} />
        )}
      </Box>
    )
  }

  // The answer form lives on the answer page. Right after a send the cached detail still shows the
  // question as open, so the card stays hidden for the seq the sent store knows. The compact card
  // asks the question itself, with the recovery buttons inside the question card.
  const compact =
    detail.actions.includes(ActionAnswer) &&
    hasOpenQuestion(detail) &&
    sent?.seq !== detail.latest?.seq

  const view = answeredView(detail, sent)
  const permission = (
    <PermissionCard
      detail={detail}
      onDone={refetch}
      onStale={refetch}
      onShowScreen={onShowScreen}
    />
  )
  return (
    // The green Answer sent card is the only bordered element, so the outer frame goes.
    <Box {...(compact || view === "sent-card" ? frameless : cardProps)}>
      {/* A self-reported pause shows its question below, so its text is left out. */}
      {detail.pause_text && !hasOpenQuestion(detail) && (
        <Text color="tone.paused.fg" whiteSpace="pre-wrap">
          {detail.pause_text}
        </Text>
      )}
      <TaskCard detail={detail} />
      {compact && permission}
      {compact && view === "none" ? (
        <Box mt="4" display="flex" flexDirection="column" gap="4">
          <AgentNotes detail={detail} />
          <AskedCard detail={detail} onDone={refetch} onStale={refetch} />
          <EarlierRounds detail={detail} />
        </Box>
      ) : (
        <TicketReading detail={detail} sent={sent} />
      )}
      {!compact && (
        <>
          {permission}
          <RecoveryActions detail={detail} onDone={refetch} onStale={refetch} />
        </>
      )}
    </Box>
  )
}
