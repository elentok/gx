import { Box, chakra, Text } from "@chakra-ui/react"
import { useState, type ReactNode, type RefObject } from "react"
import { usePublishHeaderBottom } from "../page/usePublishHeaderBottom"
import { HistoryButton } from "../page/history/HistoryButton"
import { MascotToggle } from "../page/shell/MascotToggle"
import { DraftIcon } from "../page/shell/SidebarRows"
import { TextBox } from "../ui/text-box/TextBox"
import { DRAFT_SAVE_LABELS } from "./draftSaveLabels"
import { SaveIndicator, type SaveStatus } from "./SaveIndicator"

interface Props {
  label: string
  project: string
  projects: string[]
  slug: string
  slugError: string | undefined
  slugInput: RefObject<HTMLInputElement | null>
  status: SaveStatus
  /** The ⋯ menu, last in the title row. */
  menu: ReactNode
  /** The Starred title mark, after the title. */
  mark?: ReactNode
  onRename: () => void
  onHistory: () => void
  onPickProject: (project: string) => void
  onSlug: (slug: string) => void
}

/** The draft page's title row (name, rename, save status) and the project / epic slug bar. */
export function DraftHeader({
  label,
  project,
  projects,
  slug,
  slugError,
  slugInput,
  status,
  menu,
  mark,
  onRename,
  onHistory,
  onPickProject,
  onSlug,
}: Props) {
  const [row, setRow] = useState<HTMLElement | null>(null)
  usePublishHeaderBottom(row)
  return (
    <>
      <Box ref={setRow} display="flex" alignItems="center" gap="2" pt="3" flexShrink="0">
        <MascotToggle />
        <DraftIcon />
        <Text
          as="h1"
          fontSize="lg"
          fontWeight="600"
          color={slug.trim() ? "text" : "text.dim"}
          minW="0"
          truncate
        >
          {label}
        </Text>
        {mark}
        <chakra.button
          type="button"
          aria-label="Rename"
          title="Rename"
          onClick={onRename}
          color="text.dim"
          h="32px"
          w="32px"
          flexShrink="0"
          borderRadius="control"
          _hover={{ bg: "surface", color: "text" }}
        >
          <svg
            width="14"
            height="14"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden
          >
            <path d="M3 13l.6-3 6.9-6.9a1.3 1.3 0 0 1 1.8 0l.6.6a1.3 1.3 0 0 1 0 1.8L6 12.4z" />
          </svg>
        </chakra.button>
        <Box flex="1" />
        <HistoryButton onClick={onHistory} />
        <SaveIndicator status={status} labels={DRAFT_SAVE_LABELS} />
        {menu}
      </Box>
      <Box
        display="flex"
        alignItems="center"
        gap="2"
        py="3"
        borderBottomWidth="1px"
        borderColor="hairline"
        flexShrink="0"
      >
        {projects.length > 1 && (
          <>
            <chakra.select
              aria-label="Project"
              value={project}
              onChange={(e) => onPickProject(e.target.value)}
              fontSize="16px"
              h="40px"
              px="3"
              borderRadius="control"
              bg="tone.running.bg"
              color="tone.running.fg"
              fontWeight="600"
            >
              {projects.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </chakra.select>
            <Text color="text.dim" fontSize="lg">
              /
            </Text>
          </>
        )}
        <TextBox
          kind="line"
          verbatim
          label="Epic slug"
          hideLabel
          name="epic-slug"
          invalid={!!slugError}
          ref={slugInput}
          flex="1"
          minW="0"
          placeholder="my-epic"
          value={slug}
          onChange={(e) => onSlug(e.currentTarget.value)}
        />
      </Box>
    </>
  )
}
