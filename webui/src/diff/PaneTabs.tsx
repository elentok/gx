import { Box, chakra } from "@chakra-ui/react"

export type PaneTab = "files" | "diff" | "comments"
export const PHONE_TABS = ["files", "diff", "comments"] as const
export const LEFT_TABS = ["files", "comments"] as const

const NAMES: Record<PaneTab, string> = { files: "Files", diff: "Diff", comments: "Comments" }

type TabsProps<T extends PaneTab> = {
  tab: T
  tabs: readonly T[]
  fileCount: number
  commentCount: number
  onChange: (t: T) => void
}

const countOf = (t: PaneTab, p: { fileCount: number; commentCount: number }) =>
  t === "files" ? p.fileCount : t === "comments" ? p.commentCount : null

/** The phone's Files / Diff / Comments underline tabs, with count badges. */
export function PhoneTabs<T extends PaneTab>(p: TabsProps<T>) {
  return (
    <Box
      role="tablist"
      data-mock-part="tabs"
      display="flex"
      mt="10px"
      borderBottom="1px solid"
      borderColor="border"
    >
      {p.tabs.map((t) => {
        const count = countOf(t, p)
        return (
          <chakra.button
            key={t}
            type="button"
            role="tab"
            aria-selected={t === p.tab}
            onClick={() => p.onChange(t)}
            h="40px"
            px="14px"
            display="inline-flex"
            alignItems="center"
            gap="6px"
            fontSize="13.5px"
            mb="-1px"
            borderBottom="2px solid"
            borderColor={t === p.tab ? "text" : "transparent"}
            color={t === p.tab ? "text" : "text.muted"}
          >
            {NAMES[t]}
            {count !== null && " "}
            {count !== null && (
              <Box
                as="span"
                fontSize="11.5px"
                px="6px"
                borderRadius="full"
                bg="kind.design.bg"
                color="kind.design.fg"
              >
                {count}
              </Box>
            )}
          </chakra.button>
        )
      })}
    </Box>
  )
}

/** The wide left column's Files / Comments pair. */
export function LeftTabs<T extends PaneTab>(p: TabsProps<T>) {
  return (
    <Box
      role="tablist"
      data-mock-part="tabs"
      display="flex"
      gap="0.5"
      p="0.5"
      mb="3"
      bg="surface.raised"
      borderRadius="box"
    >
      {p.tabs.map((t) => (
        <chakra.button
          key={t}
          type="button"
          role="tab"
          aria-selected={t === p.tab}
          onClick={() => p.onChange(t)}
          flex="1"
          h="30px"
          px="3"
          fontSize="13px"
          borderRadius="control"
          bg={t === p.tab ? "hairline" : "transparent"}
          color={t === p.tab ? "text" : "text.dim"}
        >
          {`${NAMES[t]} ${countOf(t, p)}`}
        </chakra.button>
      ))}
    </Box>
  )
}
