import { Box, Text } from "@chakra-ui/react"
import type { DetailRound, TicketDetail } from "../generated/server"
import { Markdown } from "../page/markdown/Markdown"
import { Card } from "../ui/card/Card"
import { withKeys } from "../uniqueKeys"
import { answeredView, type Sent } from "./answer"
import { AnswerResult } from "./AnswerResult"
import { Collapsible } from "../page/ticket/Collapsible"

export const askerLabel = (latest: { by?: string } | null | undefined) =>
  latest?.by === "gx" ? "GX ASKS" : "THE AGENT ASKS"

export const Label = ({ children }: { children: string }) => (
  <Text
    fontFamily="condensed"
    fontSize="xs"
    fontWeight="600"
    textTransform="uppercase"
    color="fg.muted"
  >
    {children}
  </Text>
)

function EarlierRound({ round }: { round: DetailRound }) {
  return (
    <Text>
      #{round.seq} · {round.by} · {round.summary} ({round.outcome})
    </Text>
  )
}

export function AgentNotes({ detail }: { detail: TicketDetail }) {
  const handoff = detail.latest?.handoff
  if (!handoff) return null
  return (
    <Collapsible label="Agent's notes">
      <Markdown epic={detail.epic} smallHeadings>
        {handoff}
      </Markdown>
    </Collapsible>
  )
}

// The reading view, or the answered card once the latest round has an answer.
export function TicketReading({
  detail,
  sent = null,
}: {
  detail: TicketDetail
  sent?: Sent | null
}) {
  const { latest } = detail
  const view = answeredView(detail, sent)

  return (
    <Box mt="4" display="flex" flexDirection="column" gap="4">
      {view === "sent-card" && <AgentNotes detail={detail} />}
      {view !== "none" && <AnswerResult detail={detail} sent={sent} />}
      {latest && view === "none" && (
        <>
          <Box>
            <Label>{askerLabel(latest)}</Label>
            {latest.text ? (
              <Markdown epic={detail.epic}>{latest.text}</Markdown>
            ) : (
              <Text>{latest.summary}</Text>
            )}
          </Box>
          <AgentNotes detail={detail} />
          {detail.chat.length > 0 && (
            <Box display="flex" flexDirection="column" gap="2">
              {withKeys(detail.chat, (m) => `${m.from}|${m.text}`).map(({ item: m, key }) => (
                <Card key={key}>
                  <Label>{m.from}</Label>
                  <Text>{m.text}</Text>
                </Card>
              ))}
            </Box>
          )}
          {latest.prompt && <Text>{latest.prompt}</Text>}
          {latest.closed_reason && <Text>Closed: {latest.closed_reason}</Text>}
        </>
      )}
      <EarlierRounds detail={detail} muted={view === "sent-card"} />
    </Box>
  )
}

export function EarlierRounds({ detail, muted }: { detail: TicketDetail; muted?: boolean }) {
  if (detail.rounds.length === 0) return null
  return (
    <Collapsible muted={muted} label={`Earlier rounds (${detail.rounds.length})`}>
      {detail.rounds.map((r) => (
        <EarlierRound key={r.seq} round={r} />
      ))}
    </Collapsible>
  )
}
