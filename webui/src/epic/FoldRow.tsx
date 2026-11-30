import { chakra } from "@chakra-ui/react"
import { useWide } from "../useWide"
import type { FoldItem } from "./folds"
import { indentMargin } from "./rows"

// The button that shows or hides a run of closed tickets, in place in the list.
export function FoldRow({
  fold,
  onToggle,
}: {
  fold: Extract<FoldItem, { kind: "fold" }>
  onToggle: () => void
}) {
  const wide = useWide()
  const count = fold.hidden.length
  return (
    <chakra.button
      type="button"
      aria-expanded={fold.open}
      data-mock-part={fold.indent === 0 ? "fold-row" : "fork-fold-row"}
      onClick={onToggle}
      ml={indentMargin(fold.indent, wide)}
      minH={wide ? undefined : "44px"}
      py="6px"
      fontSize="13px"
      textAlign="center"
      color="text.muted"
      borderWidth="1px"
      borderStyle="dashed"
      borderColor="hairline.folded"
      borderRadius="box"
      cursor="pointer"
      css={{ "@media (hover: hover)": { "&:hover": { color: "white", bg: "surface.raised" } } }}
    >
      {fold.open ? `Hide ${count} tickets` : `${count} more tickets`}
    </chakra.button>
  )
}
