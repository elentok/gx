import { Box, Text } from "@chakra-ui/react"
import type { Picture as WirePicture, Repair } from "../generated/mockreview"
import { Button } from "../ui/button/Button"
import { Card } from "../ui/card/Card"
import { Chip } from "../ui/chip/Chip"
import { Compare } from "../ui/compare/Compare"
import { SaveFailed } from "./SaveFailed"
import type { Answers } from "./useAnswers"

const picture = (label: string, { url, width, height }: WirePicture) => ({
  label,
  src: url,
  w: width,
  h: height,
})

/** The repairs gx made without asking, each with its Undo while answers are taken. */
export function UpdateCard({ repairs, answers }: { repairs: Repair[]; answers?: Answers }) {
  return (
    <Card data-mock-part="mock-update">
      <Box display="flex" flexDirection="column" gap="3">
        <Text as="h2" data-focus="title" tabIndex={-1} fontSize="sm" color="text.muted">
          Mock updates gx already made ({repairs.length})
        </Text>
        {repairs.map((r) => {
          const undone = answers?.undone(r) ?? false
          // Several differences of a repair can share one proof.
          const proofs = [...new Set(r.proofs.map((p) => p.proof))]
          return (
            <Box key={r.id} display="flex" flexDirection="column" gap="3">
              <Box display="flex" flexDirection="column" gap="1">
                <Box display="flex" flexWrap="wrap" alignItems="center" gap="2">
                  <Text fontFamily="condensed" fontSize="lg" fontWeight="600">
                    {r.title}
                  </Text>
                  {undone && <Chip tone="muted">Undone</Chip>}
                </Box>
                {proofs.map((proof) => (
                  <Text key={proof} fontSize="sm" color="text.muted">
                    {proof}
                  </Text>
                ))}
              </Box>
              <Compare left={picture("Before", r.before)} right={picture("After", r.after)} />
              {answers && (
                <Box>
                  <Button size="sm" emphasis="secondary" onClick={() => answers.mark(r, !undone)}>
                    {undone ? "Keep update" : "Undo update"}
                  </Button>
                </Box>
              )}
              {answers?.markFailed(r) && <SaveFailed onRetry={() => answers.retryMark(r)} />}
            </Box>
          )
        })}
      </Box>
    </Card>
  )
}
