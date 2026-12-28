import { Box, chakra, Spinner, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { withKeys } from "../uniqueKeys"
import { epicBadge } from "../view"
import { AttachPrButton } from "./AttachPrButton"
import {
  CardActionAttachPR,
  CardActionCreatePR,
  CardActionMarkMerged,
  CardActionTryAgain,
  EpicStateOpeningPR,
  EpicStateWritingPRText,
  PRActivityBad,
  PRActivityGood,
  PRActivityWarning,
  type CardAction,
  type EpicDetail,
  type PRActivityEntry,
} from "../generated/server"
import { EpicActionButton } from "../page/epics/EpicActionButton"
import { postEpicCreatePR, postEpicStopOpeningPR, postEpicTryAgain } from "../epics/queue"
import { ticketHref } from "../hrefs"
import { Button } from "../ui/button/Button"

export const action = (detail: EpicDetail, kind: string): CardAction | undefined =>
  detail.pr_actions?.find((a) => a.kind === kind)

function TryAgainButton({
  detail,
  label,
  onChanged,
  inCard,
}: {
  detail: EpicDetail
  label: string
  onChanged: () => void
  inCard?: boolean
}) {
  return (
    <EpicActionButton
      address={detail.address}
      state={detail.state ?? ""}
      post={postEpicTryAgain}
      label={label}
      tone="muted"
      emphasis={inCard ? "secondary" : undefined}
      size={inCard ? "sm" : undefined}
      mockPart={inCard ? "try-again" : undefined}
      pendingLabel="Trying again…"
      onDone={onChanged}
    />
  )
}

/** The action row's Create PR and Mark as merged, as the server's pr_actions offer them. */
export function PrActions({
  detail,
  onChanged,
  onMarkMerged,
  focusCreate,
  onCreateFocused,
  onAttached,
}: {
  detail: EpicDetail
  onChanged: () => void
  onAttached: () => void
  /** Moves focus to Create PR as soon as it is on the page. */
  focusCreate?: boolean
  onCreateFocused?: () => void
  /** The registry's Mark as merged: it confirms on the button it is run from. */
  onMarkMerged?: { disabled: boolean; run: (anchor: HTMLElement) => void }
}) {
  const create = action(detail, CardActionCreatePR)
  const markMerged = action(detail, CardActionMarkMerged)
  const attach = action(detail, CardActionAttachPR)
  return (
    <>
      {create && (
        <EpicActionButton
          ref={
            focusCreate
              ? (button) => {
                  if (!button) return
                  button.focus()
                  onCreateFocused?.()
                }
              : undefined
          }
          address={detail.address}
          state={detail.state ?? ""}
          post={postEpicCreatePR}
          label={create.label}
          tone="done"
          pendingLabel="Creating PR…"
          onDone={onChanged}
          mockPart="create-pr"
        />
      )}
      {attach && (
        <AttachPrButton
          address={detail.address}
          state={detail.state ?? ""}
          label={attach.label}
          onChanged={onChanged}
          onAttached={onAttached}
        />
      )}
      {markMerged && onMarkMerged && (
        <Button
          tone="muted"
          emphasis="secondary"
          data-mock-part="mark-merged"
          disabled={onMarkMerged.disabled}
          onClick={(e) => onMarkMerged.run(e.currentTarget)}
        >
          {markMerged.label}
        </Button>
      )}
    </>
  )
}

const openFailed = (detail: EpicDetail) => detail.state === EpicStateOpeningPR && !!detail.pr_notice

/** The stage line and dim line of an epic on its way to a PR. A failed open has PrNotice instead of the dim line. */
export function PrStage({ detail }: { detail: EpicDetail }) {
  const opening = detail.state === EpicStateOpeningPR
  if (!opening && detail.state !== EpicStateWritingPRText) return null
  // A failed open is still in Opening PR, but the server's words and Working say it failed.
  const words = opening ? epicBadge(EpicStateOpeningPR) : detail.status_words
  return (
    <>
      <Box
        data-testid="pr-stage"
        data-mock-part="stage"
        display="flex"
        alignItems="center"
        gap="8px"
        mt="10px"
        fontSize="14px"
        fontWeight="600"
        color="tone.running.fg"
      >
        {(opening || detail.working) && <Spinner size="sm" w="14px" h="14px" />}
        {words}
      </Box>
      {!openFailed(detail) && (
        <Text
          data-testid="pr-dim-line"
          data-mock-part="dim-line"
          mt="10px"
          fontSize="14px"
          color="text.dim"
        >
          {opening
            ? "gx is pushing the branch and opening the draft PR."
            : "gx opens the draft PR when the text is ready."}
        </Text>
      )}
    </>
  )
}

const PHONE_STOP = { height: "44px", width: "100%", justifyContent: "center" }

/** The red notice: a paused epic's text ("CI failing", "PR text failed"), or why the PR did not open. */
export function PrNotice({ detail, children }: { detail: EpicDetail; children?: ReactNode }) {
  if (!detail.pr_notice) return null
  return (
    <Box
      role="region"
      aria-label={openFailed(detail) ? "Could not open PR" : "Paused"}
      data-testid="pr-notice"
      data-mock-part="notice"
      mt="14px"
      bg="rgba(255,112,102,0.10)"
      borderRadius="box"
      px="14px"
      py="10px"
      fontSize="14px"
      lineHeight="1.5"
      color="tone.paused.text"
    >
      <Text>{detail.pr_notice}</Text>
      {children}
    </Box>
  )
}

/** The notice's buttons for an epic with no PR. With a PR, the PR card's header holds Try again. */
export function PrNoticeButtons({
  detail,
  wide,
  onChanged,
  onStopped,
}: {
  detail: EpicDetail
  wide: boolean
  onChanged: () => void
  onStopped: () => void
}) {
  const tryAgain = action(detail, CardActionTryAgain)
  return (
    <>
      {openFailed(detail) && (
        <Box mt="2" css={wide ? undefined : { "& button": PHONE_STOP }}>
          <EpicActionButton
            address={detail.address}
            state={detail.state ?? ""}
            post={postEpicStopOpeningPR}
            label="Stop opening PR"
            pendingLabel="Stopping…"
            tone="muted"
            emphasis="secondary"
            size={wide ? "sm" : "md"}
            mockPart="stop-opening-pr"
            onDone={() => {
              onStopped()
              onChanged()
            }}
          />
        </Box>
      )}
      {tryAgain && (
        <Box mt="2" css={wide ? undefined : { "& button": { height: "44px" } }}>
          <TryAgainButton detail={detail} label={tryAgain.label} onChanged={onChanged} />
        </Box>
      )}
    </>
  )
}

const DOT: Record<string, string> = {
  [PRActivityGood]: "tone.done.fg",
  [PRActivityWarning]: "tone.waiting.fg",
  [PRActivityBad]: "tone.paused.fg",
}

const clock = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime())
    ? ""
    : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false })
}

function ActivityList({ entries }: { entries: PRActivityEntry[] }) {
  return (
    <Box
      as="ul"
      data-mock-part="activity-list"
      listStyleType="none"
      mt="2"
      mb="0"
      mx="0"
      p="0"
      display="flex"
      flexDirection="column"
    >
      {withKeys(entries, (e) => JSON.stringify(e)).map(({ item: e, key }) => (
        <Box
          as="li"
          key={key}
          display="grid"
          gridTemplateColumns="64px 14px 1fr"
          gap="10px"
          py="6px"
          fontSize="14px"
          alignItems="start"
        >
          <chakra.time
            dateTime={e.time}
            fontFamily="mono"
            fontSize="12px"
            color="text.faint"
            pt="2px"
          >
            {clock(e.time)}
          </chakra.time>
          <Box
            data-testid="pr-dot"
            data-kind={e.kind}
            w="10px"
            h="10px"
            borderRadius="full"
            mt="5px"
            bg={DOT[e.kind] ?? "text.muted"}
          />
          <span>
            {e.text}
            {e.ticket && (
              <>
                {" · "}
                <chakra.a
                  href={ticketHref(e.ticket)}
                  color="tone.running.fg"
                  fontFamily="mono"
                  fontSize="13px"
                >
                  {`ticket ${e.ticket.split("/").pop()}`}
                </chakra.a>
              </>
            )}
            {e.detail && (
              <Text as="span" display="block" color="text.dim" fontSize="13px">
                {e.detail}
              </Text>
            )}
          </span>
        </Box>
      ))}
    </Box>
  )
}

/** Every epic with a PR has this card, merged or not. Entries are newest first, as the server sends them. */
export function PrCard({
  detail,
  wide,
  onChanged,
  focusButton,
  onButtonFocused,
}: {
  detail: EpicDetail
  wide: boolean
  onChanged: () => void
  /** Moves focus to the PR button as soon as it is on the page. */
  focusButton?: boolean
  onButtonFocused?: () => void
}) {
  const pr = detail.pr
  if (!pr) return null
  const entries = detail.pr_activity ?? []
  const tryAgain = action(detail, CardActionTryAgain)
  return (
    <Box
      as="section"
      aria-label="PR activity"
      data-testid="pr-activity"
      data-mock-part="pr-card"
      mt="16px"
      borderWidth="1px"
      borderColor="border"
      bg="surface"
      borderRadius="box"
      px="16px"
      py="14px"
    >
      <Box display="flex" flexWrap="wrap" alignItems="center" gap="10px">
        <Box as="h3" fontSize="17px" fontWeight="600" m="0">
          PR activity
        </Box>
        <Box flex="1" />
        <Box
          display="flex"
          gap="10px"
          // On a phone the buttons take their own line under the title.
          flexBasis={wide ? undefined : "100%"}
          css={wide ? undefined : { "& button": { height: "44px" } }}
        >
          {tryAgain && (
            <TryAgainButton detail={detail} label={tryAgain.label} onChanged={onChanged} inCard />
          )}
          <Button
            ref={
              focusButton
                ? (button: HTMLButtonElement | null) => {
                    if (!button) return
                    button.focus()
                    onButtonFocused?.()
                  }
                : undefined
            }
            tone="muted"
            emphasis="secondary"
            size="sm"
            data-mock-part="pr-button"
            onClick={() => window.open(pr.url, "_blank", "noopener,noreferrer")}
          >
            {`PR #${pr.number}`}
          </Button>
        </Box>
      </Box>
      <PrNotice detail={detail} />
      {entries.length === 0 ? (
        <Text data-mock-part="empty" mt="2" fontSize="14px" color="text.dim">
          Nothing yet. gx is watching the PR.
        </Text>
      ) : (
        <ActivityList entries={entries} />
      )}
    </Box>
  )
}
