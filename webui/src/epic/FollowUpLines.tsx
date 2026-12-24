import { Box, chakra, Text } from "@chakra-ui/react"
import { useState } from "react"
import { CloseDialog } from "../page/followups/CloseDialog"
import { postReadyCloseFollowUp } from "../followups/followUpWrites"
import { ticketHref } from "../hrefs"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { GxMenu } from "../ui/menu/Menu"
import { MoreActionsButton } from "../ui/menu/MoreActionsButton"
import { Collapsible } from "../page/ticket/Collapsible"
import { useWide } from "../useWide"
import type { EpicFollowUp } from "../generated/server"
import { MoveDialog } from "./MoveDialog"

const LEAVES_HINT = "It leaves this ticket. A ticket with no follow-ups left is removed."

/**
 * The follow-ups one Ready-epic ticket was made from, one line each. With `actions` each line
 * ends with Close and Move to a backlog, which open their dialogs; `onDone` gets the address of
 * the follow-up that left.
 */
export function FollowUpLines({
  followUps,
  actions,
  mockPart,
  onDone,
}: {
  followUps: EpicFollowUp[]
  actions: boolean
  mockPart: string
  onDone: (address: string) => void
}) {
  const wide = useWide()
  const [dialog, setDialog] = useState<{ kind: "close" | "move"; f: EpicFollowUp }>()
  const done = () => {
    if (dialog) onDone(dialog.f.address)
    setDialog(undefined)
  }
  return (
    <>
      <Box
        as="ul"
        data-mock-part={mockPart}
        listStyleType="none"
        // The negative top takes back part of the page list's gap, which would part the lines from their card.
        m="-4px 0 8px"
        ml={wide ? "34px" : "14px"}
        borderLeft={wide ? undefined : "1px solid {colors.border}"}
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
              <Box
                display="flex"
                flexWrap="wrap"
                alignItems="center"
                columnGap="8px"
                rowGap={wide ? "2px" : "8px"}
              >
                <Text as="span" fontSize="12px" color="text.muted">
                  follow-up {f.number}
                </Text>
              </Box>
              {f.decisions && f.decisions.length > 0 && (
                <Collapsible muted label={`Decisions (${f.decisions.length})`}>
                  <Box display="flex" flexDirection="column" gap="8px">
                    {f.decisions.map((d) => (
                      <Box key={d} display="flex" flexWrap="wrap" alignItems="center" gap="8px">
                        <Chip tone="muted" fontSize="xs" outlined>
                          Decided by agent
                        </Chip>
                        <Text as="span" fontSize="12px" color="text.muted" flexBasis="100%">
                          {d}
                        </Text>
                      </Box>
                    ))}
                  </Box>
                </Collapsible>
              )}
            </Box>
            {actions && !wide && (
              <GxMenu
                trigger={<MoreActionsButton />}
                items={[
                  {
                    value: "move",
                    label: "Move to a backlog",
                    onSelect: () => setDialog({ kind: "move", f }),
                  },
                  {
                    value: "close",
                    label: "Close",
                    onSelect: () => setDialog({ kind: "close", f }),
                  },
                ]}
              />
            )}
            {actions && wide && (
              <Box display="flex" gap="4px">
                <Button
                  emphasis="ghost"
                  tone="muted"
                  size="sm"
                  weight="regular"
                  onClick={() => setDialog({ kind: "move", f })}
                >
                  Move to a backlog
                </Button>
                <Button
                  emphasis="ghost"
                  tone="muted"
                  size="sm"
                  weight="regular"
                  onClick={() => setDialog({ kind: "close", f })}
                >
                  Close
                </Button>
              </Box>
            )}
          </Box>
        ))}
      </Box>
      {dialog?.kind === "close" && (
        <CloseDialog
          address={dialog.f.address}
          title={dialog.f.title}
          hint={LEAVES_HINT}
          post={postReadyCloseFollowUp}
          onClose={() => setDialog(undefined)}
          onDone={done}
        />
      )}
      {dialog?.kind === "move" && (
        <MoveDialog
          address={dialog.f.address}
          title={dialog.f.title}
          hint={LEAVES_HINT}
          onClose={() => setDialog(undefined)}
          onDone={done}
        />
      )}
    </>
  )
}
