import { Box, chakra, Text } from "@chakra-ui/react"
import { ticketHref } from "../hrefs"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import type { EpicFollowUp } from "../generated/server"

/**
 * The follow-ups one Ready-epic ticket was made from, one line each. With `actions` each line
 * ends with Close and Move to a backlog; the dialogs come with a later ticket.
 */
export function FollowUpLines({
  followUps,
  actions,
  mockPart,
}: {
  followUps: EpicFollowUp[]
  actions: boolean
  mockPart: string
}) {
  return (
    <Box
      as="ul"
      data-mock-part={mockPart}
      listStyleType="none"
      m="4px 0 8px"
      ml="34px"
      p="0"
      display="flex"
      flexDirection="column"
    >
      {followUps.map((f) => (
        <Box
          as="li"
          key={f.address}
          data-follow-up={f.address}
          display="flex"
          alignItems="center"
          justifyContent="space-between"
          gap="12px"
          minH="44px"
          pl="12px"
          py="6px"
        >
          <Box display="flex" flexDirection="column" gap="2px" minW="0">
            <chakra.a href={ticketHref(f.address)} fontSize="14px" lineHeight="22px" color="text">
              {f.title}
            </chakra.a>
            <Box display="flex" flexWrap="wrap" alignItems="center" gap="8px">
              <Text as="span" fontSize="12px" color="text.muted">
                follow-up {f.number}
              </Text>
              {f.decisions?.map((d) => (
                <Box key={d} display="inline-flex" alignItems="center" gap="8px">
                  <Chip tone="muted" fontSize="xs" outlined>
                    Decided by agent
                  </Chip>
                  <Text as="span" fontSize="12px" color="text.muted">
                    {d}
                  </Text>
                </Box>
              ))}
            </Box>
          </Box>
          {actions && (
            <Box display="flex" gap="4px">
              <Button emphasis="ghost" tone="muted" size="sm" weight="regular">
                Move to a backlog
              </Button>
              <Button emphasis="ghost" tone="muted" size="sm" weight="regular">
                Close
              </Button>
            </Box>
          )}
        </Box>
      ))}
    </Box>
  )
}
