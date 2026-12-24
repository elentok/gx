import { Box, chakra, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { TextBox } from "../../ui/text-box/TextBox"

/** The frame, search box and error line of a pick list; the rows are its children. */
export function PickerPanel({
  testId,
  name,
  searchLabel,
  query,
  onQuery,
  failure,
  maxW,
  listMaxH,
  mockPart,
  children,
}: {
  mockPart?: string
  testId: string
  /** Name of the search box. */
  name: string
  /** Label and placeholder of the search box. */
  searchLabel: string
  query: string
  onQuery: (q: string) => void
  failure?: string
  maxW?: string
  listMaxH?: string
  children: ReactNode
}) {
  return (
    <Box
      data-testid={testId}
      data-mock-part={mockPart}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      p="2"
      maxW={maxW}
    >
      <TextBox
        kind="search"
        name={name}
        label={searchLabel}
        hideLabel
        placeholder={searchLabel}
        mb="2"
        value={query}
        onChange={(e) => onQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") onQuery("")
        }}
      />
      <Box maxH={listMaxH} overflowY={listMaxH ? "auto" : undefined}>
        {children}
      </Box>
      {failure ? (
        <Box
          role="alert"
          mt="2"
          fontSize="14px"
          bg="tone.paused.bg"
          color="tone.paused.text"
          borderRadius="control"
          px="3"
          py="2"
        >
          {failure}
        </Box>
      ) : null}
    </Box>
  )
}

/** One row of a pick list: the title on the left, a dim label on the right. */
export function PickerRow({
  title,
  label,
  onClick,
  selected,
}: {
  title: string
  label: string
  onClick: () => void
  selected?: boolean
}) {
  return (
    <chakra.button
      type="button"
      display="flex"
      justifyContent="space-between"
      alignItems="center"
      w="full"
      textAlign="left"
      px="2"
      py="1"
      borderRadius="control"
      cursor="pointer"
      aria-pressed={selected}
      bg={selected ? "surface.hover" : undefined}
      _hover={{ bg: "surface.hover" }}
      onClick={onClick}
    >
      <span>{title}</span>
      <Text as="span" fontSize="13px" color="text.dim" whiteSpace="nowrap" flexShrink={0} ml="2">
        {label}
      </Text>
    </chakra.button>
  )
}
