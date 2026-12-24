import { Box, Text } from "@chakra-ui/react"
import type { Group, Review } from "../generated/mockreview"
import { Card } from "../ui/card/Card"
import { Chip } from "../ui/chip/Chip"
import { UpdateCard } from "./UpdateCard"

const counted = (n: number, noun: string) => `${n} ${noun}${n === 1 ? "" : "s"}`

/** What a finished review came to. */
export function Summary({
  review,
  answerWords,
}: {
  review: Review
  answerWords: (group: Group) => string
}) {
  // An undone update is counted with the fix tickets.
  const updates = review.repairs.filter((r) => !r.undone)
  return (
    <>
      <Card title="Review finished" titleFocus="summary" data-mock-part="review-summary">
        <Box display="flex" flexDirection="column" gap="2">
          <Text mb="1">
            {counted(review.fix_tickets.length, "fix ticket")} created,{" "}
            {counted(updates.length, "mock update")}. gx checks every screen again after the fixes.
          </Text>
          {review.groups.map((g) => (
            <Card key={g.id}>
              <Box display="flex" justifyContent="space-between" alignItems="center" gap="3">
                <Box>
                  <Text>{g.title}</Text>
                  {g.fix_tickets.length > 0 && (
                    <Text fontSize="sm" color="text.muted">
                      {`Fix ticket${g.fix_tickets.length === 1 ? "" : "s"} ${g.fix_tickets.join(", ")}`}
                    </Text>
                  )}
                </Box>
                <Chip tone="done">{answerWords(g)}</Chip>
              </Box>
            </Card>
          ))}
        </Box>
      </Card>
      {updates.length > 0 && <UpdateCard repairs={updates} />}
    </>
  )
}
