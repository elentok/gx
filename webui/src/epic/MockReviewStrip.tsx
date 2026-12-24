import { Box } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { LuImages } from "react-icons/lu"
import { apiFetch } from "../apiFetch"
import { StateWaiting, type Review } from "../generated/mockreview"
import { epicHref } from "../hrefs"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import type { EpicDetail } from "./detail"

const plural = (n: number, noun: string) => `${n} ${noun}${n === 1 ? "" : "s"}`

function countLine({ total, answered, updates }: Review) {
  const groups = total - answered
  const parts = [
    groups > 0 && `${plural(groups, "group")} to answer`,
    updates > 0 && `${plural(updates, "mock update")} to check`,
  ].filter(Boolean)
  return parts.length > 0 ? `${parts.join(", ")}.` : ""
}

const hasPausedReview = (detail: EpicDetail) => detail.rows.some((r) => r.review_link)

/** The epic page's notice that its mock review waits for the Person. */
export function MockReviewStrip({ detail }: { detail: EpicDetail }) {
  const { address } = detail
  const [review, setReview] = useState<{ address: string; data: Review }>()
  // A new detail is a change on the server, which may have moved the counts, so it reads again.
  useEffect(() => {
    // Only an epic with a paused review ticket has one to read, so other epics make no request.
    if (!hasPausedReview(detail)) return
    let stale = false
    apiFetch(`/v1/mock-review?address=${encodeURIComponent(detail.address)}`)
      .then(async (res) => {
        if (!res.ok) return
        const data = (await res.json()) as Review
        if (!stale) setReview({ address: detail.address, data })
      })
      // No answer means no strip: the sidebar and the ticket card still lead to the review.
      .catch(() => {})
    return () => {
      stale = true
    }
  }, [detail])

  if (!hasPausedReview(detail) || review?.address !== address) return null
  if (review.data.state !== StateWaiting) return null
  return (
    <Box data-mock-part="epic-review-card" mt="3">
      <Strip
        tone="waiting"
        icon={<LuImages />}
        title="Mock review needed"
        detail={countLine(review.data)}
        actions={
          <Button asChild tone="waiting">
            <a href={`${epicHref(address)}/mock-review`}>Review mocks</a>
          </Button>
        }
      />
    </Box>
  )
}
