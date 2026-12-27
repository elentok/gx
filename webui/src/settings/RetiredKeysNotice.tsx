import { Box, chakra, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"
import { useWrite } from "../useWrite"
import { removeChange } from "./settingsApi"
import type { WriteSetting } from "./SettingsRow"

const FOCUSABLE = "a[href], button, input, select, textarea, [tabindex]"

/** Focuses the first settings row's control, so the removed button does not drop the keyboard to the page start. */
function focusFirstRow() {
  const page = document.querySelector('[data-mock-part="page"]')
  const rows = page?.querySelectorAll<HTMLElement>("[data-setting-control]") ?? []
  for (const row of rows) {
    const control = row.matches(FOCUSABLE) ? row : row.querySelector<HTMLElement>(FOCUSABLE)
    if (control) return control.focus()
  }
  // Checks, Models and read-only pages have no marked row; skip the back arrow.
  page?.querySelector<HTMLElement>(`:is(${FOCUSABLE}):not([aria-label^="Back to"])`)?.focus()
}

function RetiredKeyLine({
  name,
  href,
  onWrite,
}: {
  name: string
  href: string
  onWrite: WriteSetting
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
        onClick={() =>
          void write.run(() => onWrite([removeChange(name)]), { onDone: focusFirstRow })
        }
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
}: {
  keys: string[]
  /** The project's Pull requests section, where the replacement lives. */
  href: string
  onWrite: WriteSetting
}) {
  return keys.map((name) => <RetiredKeyLine key={name} name={name} href={href} onWrite={onWrite} />)
}
