import { Box, chakra, Text } from "@chakra-ui/react"
import { Fragment, useEffect } from "react"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { EnvRowText, NEW, partNamer, RestartNote, rowStyle, splitEntry } from "./EnvEditor"
import { EnvEntryForm, useEnvDraft } from "./EnvEntryForm"
import type { ControlProps } from "./controls"

export type EnvRowKind = "global" | "overrides" | "project"

export interface EnvRow {
  name: string
  /** The stored text after the first "=". */
  value: string
  kind: EnvRowKind
  /** The global value a project row replaces. */
  globalValue?: string
  /** The place in the project list, for a row that holds a project entry. */
  index?: number
  /** Why a launch skips the entry, as the server sent it. */
  skip?: string
  /** False for a stored entry with no "=". */
  hasEquals: boolean
  /** Names the row among its siblings, also when two entries share a name. */
  key: string
}

const asList = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : [])

/**
 * Only applied entries merge by name. Global rows come first in global order (a skipped one keeps
 * its place), then applied project-only names, then skipped project entries in project order.
 */
export function mergeEnv(
  globalItems: string[],
  projectItems: string[],
  globalSkips: string[] = [],
  projectSkips: string[] = [],
): EnvRow[] {
  const project = new Map<string, { value: string; index: number }>()
  projectItems.forEach((item, index) => {
    const [name, value] = splitEntry(item)
    if (!projectSkips[index] && !project.has(name)) project.set(name, { value, index })
  })
  const rows: EnvRow[] = []
  const seen = new Set<string>()
  globalItems.forEach((item, i) => {
    const [name, globalValue] = splitEntry(item)
    const hasEquals = item.includes("=")
    if (globalSkips[i]) {
      rows.push({
        name,
        value: globalValue,
        kind: "global",
        skip: globalSkips[i],
        hasEquals,
        key: `g${i}`,
      })
      return
    }
    if (seen.has(name)) return
    seen.add(name)
    const own = project.get(name)
    rows.push(
      own === undefined
        ? { name, value: globalValue, kind: "global", hasEquals, key: `g${i}` }
        : {
            name,
            value: own.value,
            kind: "overrides",
            globalValue,
            index: own.index,
            hasEquals,
            key: `p${own.index}`,
          },
    )
  })
  for (const [name, { value, index }] of project) {
    if (!seen.has(name))
      rows.push({ name, value, kind: "project", index, hasEquals: true, key: `p${index}` })
  }
  projectItems.forEach((item, index) => {
    if (!projectSkips[index]) return
    const [name, value] = splitEntry(item)
    rows.push({
      name,
      value,
      kind: "project",
      index,
      skip: projectSkips[index],
      hasEquals: item.includes("="),
      key: `p${index}`,
    })
  })
  return rows
}

const chipText: Record<EnvRowKind, string> = {
  global: "Global",
  overrides: "Overrides",
  project: "Project",
}

/** What a project's agents get: the global list with the project's own entries laid over it. */
export function ProjectEnvEditor({
  entry,
  pending,
  save,
  errorText,
  invalid,
  clearError,
}: ControlProps) {
  const projectItems = entry.set ? asList(entry.value) : []
  const rows = mergeEnv(
    asList(entry.global_value),
    projectItems,
    entry.global_skip_reasons,
    entry.set ? entry.skip_reasons : undefined,
  )
  const partName = partNamer()
  const draft = useEnvDraft(clearError)
  const { open, close, openRow: openAt } = draft
  const isNew = open === NEW
  const openRow = isNew ? undefined : rows.find((r) => r.key === open)

  // Removing the project list (the link on the row) leaves no editor open.
  // biome-ignore lint/correctness/useExhaustiveDependencies: close changes every render; run only when the list goes
  useEffect(() => {
    if (!entry.set) close()
  }, [entry.set])
  const submit = (name: string, value: string) => {
    const line = `${name}=${value}`
    if (isNew) return draft.write(save, [...projectItems, line])
    if (!openRow) return
    if (openRow.kind === "global") {
      if (value === openRow.value) return close()
      return draft.write(save, [...projectItems, line])
    }
    draft.write(
      save,
      projectItems.map((it, i) => (i === openRow.index ? line : it)),
    )
  }
  // By list place, not name: a hand-written list can hold one name twice.
  const removeEntry = (at?: number) =>
    draft.write(
      save,
      projectItems.filter((_, i) => i !== at),
    )

  const editor = (row?: EnvRow) => (
    <EnvEntryForm
      draft={draft}
      mockPart={row?.kind === "overrides" ? "edit-overrides" : "env-editor-open"}
      pending={pending}
      errorText={errorText}
      invalid={invalid}
      onSubmit={submit}
      nameFixed={row !== undefined && row.kind !== "project"}
      nameAside={
        row && <Chip tone={row.kind === "global" ? "muted" : "running"}>{chipText[row.kind]}</Chip>
      }
      note={
        row?.kind === "overrides" && (
          <Text fontSize="12.5px" color="text.dim">
            Global value:{" "}
            <chakra.code fontFamily="mono" fontSize="12px" color="text">
              {row.globalValue}
            </chakra.code>
          </Text>
        )
      }
      actions={
        <>
          {row?.kind === "overrides" && (
            <Button
              size="sm"
              emphasis="secondary"
              tone="muted"
              ml="auto"
              disabled={pending}
              onClick={() => removeEntry(row.index)}
            >
              Use global
            </Button>
          )}
          {row?.kind === "project" && (
            <Button
              size="sm"
              emphasis="ghost"
              tone="deadlocked"
              ml="auto"
              disabled={pending}
              onClick={() => removeEntry(row.index)}
            >
              Delete
            </Button>
          )}
        </>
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
        {rows.map((row) => {
          if (openRow && row.key === openRow.key) {
            return <Fragment key={row.key}>{editor(row)}</Fragment>
          }
          const dim = row.kind === "global"
          const state = row.skip ? `skipped-${row.kind}` : dim ? "inherited" : undefined
          return (
            <chakra.button
              key={row.key}
              type="button"
              data-mock-part={state && partName(state)}
              {...rowStyle}
              onClick={() => openAt(row.key, row.name, row.value)}
            >
              <EnvRowText
                name={row.name}
                value={row.skip && !row.hasEquals ? undefined : row.value}
                skip={row.skip}
                dim={dim}
              />
              <Chip tone={dim ? "muted" : "running"}>{chipText[row.kind]}</Chip>
              {row.skip && (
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
        {isNew && editor()}
        <chakra.button
          type="button"
          {...rowStyle}
          fontSize="14px"
          fontWeight="600"
          color="tone.running.fg"
          onClick={() => openAt(NEW, "", "")}
        >
          + Add variable
        </chakra.button>
      </Box>
    </Box>
  )
}
