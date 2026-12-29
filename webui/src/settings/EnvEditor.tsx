import { Box, chakra, Text } from "@chakra-ui/react"
import { Fragment } from "react"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { withKeys } from "../uniqueKeys"
import { EnvEntryForm, useEnvDraft } from "./EnvEntryForm"
import type { ControlProps } from "./controls"

export const rowStyle = {
  display: "flex",
  alignItems: "center",
  gap: "2",
  minH: "56px",
  px: "3",
  py: "2",
  w: "100%",
  textAlign: "left",
  _notFirst: { borderTopWidth: "1px", borderTopColor: "hairline" },
} as const

export const oneLine = {
  overflow: "hidden",
  textOverflow: "ellipsis",
  whiteSpace: "nowrap",
} as const

/** An entry splits at its first "=", so a value that holds "=" stays whole. */
export function splitEntry(item: unknown): [string, string] {
  const text = String(item)
  const at = text.indexOf("=")
  return at < 0 ? [text, ""] : [text.slice(0, at), text.slice(at + 1)]
}

export const RestartNote = () => (
  <Text
    role="note"
    data-mock-part="restart-note"
    fontSize="13px"
    bg="tone.waiting.bg"
    color="tone.waiting.fg"
    px="3"
    py="2"
    borderRadius="control"
  >
    Changes reach new agents only. Running agents keep their env.
  </Text>
)

export const NEW = "+new"

/** A mock part name must be unique; the first row of a state keeps the bare name the mocks use. */
export function partNamer() {
  const used = new Map<string, number>()
  return (state: string) => {
    const n = (used.get(state) ?? 0) + 1
    used.set(state, n)
    return n === 1 ? state : `${state}-${n}`
  }
}

/**
 * The text of one env row. A skip reason marks it as skipped: chip, struck text and
 * the reason line. A `value` of undefined means the entry has no "=".
 */
export function EnvRowText({
  name,
  value,
  skip,
  dim,
}: {
  name: string
  value?: string
  skip?: string
  /** Inherited rows read quieter. */
  dim?: boolean
}) {
  const struck = skip ? { textDecoration: "line-through", color: "text.dim" } : {}
  const quiet = dim ? { color: "text.dim" } : {}
  return (
    <Box flex="1" minW="0" display="grid">
      <Text fontFamily="mono" fontSize="14px" fontWeight="600" {...quiet} {...oneLine} {...struck}>
        {name}
      </Text>
      {value !== undefined && (
        <Text
          fontFamily="mono"
          fontSize="13px"
          color="text.muted"
          {...quiet}
          {...oneLine}
          {...struck}
        >
          {value}
        </Text>
      )}
      {skip && (
        <Text fontSize="12.5px" fontWeight="600" color="tone.deadlocked.fg">
          Skipped at launch: {skip}
        </Text>
      )}
    </Box>
  )
}

/** The global list of agent variables as tappable rows. One row opens in place to edit. */
export function EnvEditor({ entry, pending, save, errorText, invalid, clearError }: ControlProps) {
  const v = entry.set ? entry.value : entry.default
  const items = Array.isArray(v) ? v.map(String) : []
  const keyed = withKeys(items, String)
  const partName = partNamer()
  const draft = useEnvDraft(clearError)
  const { open, openRow: openDraft } = draft

  // Keyed by content, so a reload that drops the row closes its editor.
  const openAt = open === NEW ? items.length : keyed.findIndex((k) => k.key === open)
  const isOpen = open !== undefined && openAt >= 0

  const openRow = (key: string, text: string) => {
    const [n, val] = splitEntry(text)
    openDraft(key, n, val)
  }
  const editor = (canDelete: boolean) => (
    <EnvEntryForm
      draft={draft}
      mockPart="env-editor-open"
      pending={pending}
      errorText={errorText}
      invalid={invalid}
      onSubmit={(n, val) => {
        const line = `${n}=${val}`
        draft.write(
          save,
          open === NEW ? [...items, line] : items.map((it, i) => (i === openAt ? line : it)),
        )
      }}
      actions={
        canDelete && (
          <Button
            emphasis="ghost"
            tone="deadlocked"
            size="sm"
            ml="auto"
            bg="surface.raised"
            borderColor="border"
            disabled={pending}
            onClick={() =>
              draft.write(
                save,
                items.filter((_, i) => i !== openAt),
              )
            }
          >
            Delete
          </Button>
        )
      }
    />
  )
  return (
    <Box display="grid" gap="2" w="100%" minW="0">
      <RestartNote />
      <Box
        data-mock-part="env-editor"
        borderWidth="1px"
        borderColor="hairline"
        borderRadius="box"
        bg="surface"
        overflow="hidden"
        minW="0"
      >
        {keyed.map(({ item, key }, i) => {
          if (isOpen && key === open) return <Fragment key={key}>{editor(true)}</Fragment>
          const [name, value] = splitEntry(item)
          const skip = entry.set ? entry.skip_reasons?.[i] : undefined
          return (
            <chakra.button
              key={key}
              type="button"
              {...rowStyle}
              data-mock-part={
                skip
                  ? partName(item.includes("=") ? "skipped-refused" : "skipped-no-equals")
                  : undefined
              }
              onClick={() => openRow(key, item)}
            >
              <EnvRowText name={name} value={item.includes("=") ? value : undefined} skip={skip} />
              {skip && (
                <Chip tone="deadlocked" fontSize="xs">
                  Skipped
                </Chip>
              )}
              <Text fontSize="18px" color="text.dim" aria-hidden="true">
                ›
              </Text>
            </chakra.button>
          )
        })}
        {isOpen && open === NEW && editor(false)}
        <chakra.button
          type="button"
          {...rowStyle}
          fontSize="14px"
          fontWeight="600"
          color="tone.running.fg"
          onClick={() => openRow(NEW, "")}
        >
          + Add variable
        </chakra.button>
      </Box>
    </Box>
  )
}
