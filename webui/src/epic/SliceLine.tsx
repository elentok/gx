import { Flex, Link, Text } from "@chakra-ui/react"
import { archiveHref, designHref, sliceHref } from "../hrefs"
import { slugOf } from "../slug"
import type { EpicDetail } from "./detail"

/** Where a Slice sits in its Design's list, with the way to the Design and both neighbours. */
export function SliceLine({ detail }: { detail: EpicDetail }) {
  const { slice_of: design, slice_place: place } = detail
  if (!design || !place) return null
  const { prev, next } = place
  return (
    <Flex
      data-testid="slice-line"
      data-mock-part="slice-line"
      wrap="wrap"
      columnGap="14px"
      fontSize="14px"
      color="text.dim"
      whiteSpace="normal"
      css={{ "& a": { color: "tone.running.fg" } }}
    >
      <Text as="span">
        {`Slice ${place.number} of ${place.of} of `}
        <Link href={(detail.map?.archived ? archiveHref : designHref)(design)}>
          {slugOf(design)}
        </Link>
      </Text>
      {prev && <Link href={sliceHref(prev)}>{`← ${slugOf(prev.address)}`}</Link>}
      {next && <Link href={sliceHref(next)}>{`${slugOf(next.address)} →`}</Link>}
    </Flex>
  )
}
