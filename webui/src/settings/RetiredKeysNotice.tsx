import { Box, chakra, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"
import { useWrite } from "../useWrite"
import { removeChange } from "./settingsApi"
import type { WriteSetting } from "./SettingsRow"

function RetiredKeyLine({
  name,
  href,
  onWrite,
  onRemoved,
}: {
  name: string
  href: string
  onWrite: WriteSetting
  onRemoved: () => void
}) {
  const write = useWrite()
  return (
    <Box
      data-testid="retired-key-notice"
      role="note"
      display="flex"
      flexWrap="wrap"
      gap="2"
      alignItems="center"
      mt="4"
      mb="3"
      px="3"
      py="2"
      bg="tone.waiting.bg"
      color="tone.waiting.fg"
      borderRadius="box"
    >
      <Text flex="1" minW="0" fontSize="sm">
        <chakra.a href={href} textDecoration="underline">
          <chakra.code fontFamily="mono">{name}</chakra.code> was removed. Use PR text notes
          instead.
        </chakra.a>
      </Text>
      <Button
        size="sm"
        emphasis="secondary"
        tone="muted"
        disabled={write.pending}
        onClick={() => void write.run(() => onWrite([removeChange(name)]), { onDone: onRemoved })}
      >
        Remove the old setting
      </Button>
    </Box>
  )
}

/** One line per key the project's file still holds that gx no longer reads. */
export function RetiredKeysNotice({
  keys,
  href,
  onWrite,
  onRemoved,
}: {
  keys: string[]
  /** The project's Pull requests section, where the replacement lives. */
  href: string
  onWrite: WriteSetting
  /** Runs once a key is gone; the caller moves focus, as the pressed button is gone too. */
  onRemoved: () => void
}) {
  return keys.map((name) => (
    <RetiredKeyLine key={name} name={name} href={href} onWrite={onWrite} onRemoved={onRemoved} />
  ))
}
