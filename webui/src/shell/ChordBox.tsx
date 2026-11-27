import { Box } from "@chakra-ui/react"
import { useIsTopLayer } from "../ui/modal/layers"
import { displayKey, type Chord, type ChordContext } from "./chords"

/**
 * The Chord box: lists the chords available in `ctx`, under the Leader key chip. It has no key
 * handling and no timer; whoever mounts it decides when it opens and closes.
 */
export function ChordBox({
  leader,
  ctx,
  chords,
  onClose,
}: {
  leader: string
  ctx: ChordContext
  chords: Chord[]
  onClose: () => void
}) {
  // Joins the layer stack while mounted so Esc handlers elsewhere defer to it.
  useIsTopLayer()
  const rows = chords.filter((c) => c.available(ctx))
  // The open entity's chords come first, then the app-level ones as their own group.
  const entityRows = rows.filter((c) => c.group === "entity")
  const appRows = rows.filter((c) => c.group !== "entity")
  const row = (c: Chord) => (
    <Box
      key={c.key}
      role="menuitem"
      tabIndex={-1}
      display="flex"
      gap="10px"
      alignItems="baseline"
      px="10px"
      py="1"
      borderRadius="control"
      cursor="pointer"
      _hover={{ bg: "sidebar.hover" }}
      onClick={() => {
        c.run()
        onClose()
      }}
    >
      <Box
        as="b"
        w="1ch"
        fontFamily="condensed"
        lineHeight="normal"
        fontSize="16px"
        fontWeight="700"
        color={c.danger ? "tone.paused.fg" : "text"}
      >
        {c.key}
      </Box>
      {c.label(ctx)}
    </Box>
  )

  return (
    <Box
      role="menu"
      aria-label="Chords"
      position="fixed"
      right="3"
      bottom="3"
      zIndex="popover"
      display="grid"
      gap="2px"
      minW="190px"
      p="2"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="box"
      boxShadow="0 10px 30px rgba(0, 0, 0, 0.55)"
      fontFamily="text"
      fontSize="15px"
      lineHeight="1.45"
      color="text.muted"
    >
      <Box
        as="span"
        justifySelf="start"
        ml="1"
        mb="1"
        px="10px"
        py="2px"
        borderRadius="full"
        fontFamily="condensed"
        lineHeight="normal"
        fontSize="12px"
        fontWeight="600"
        letterSpacing="0.1em"
        color="tone.running.fg"
        bg="tone.running.bg"
      >
        {displayKey(leader)}
      </Box>
      {entityRows.map(row)}
      {entityRows.length > 0 && appRows.length > 0 && (
        <Box role="separator" h="1px" mx="10px" my="1" bg="hairline" />
      )}
      {appRows.map(row)}
      <Box px="10px" pt="1" pb="2px" fontSize="12px" color="text.faint" textAlign="right">
        esc closes
      </Box>
    </Box>
  )
}
