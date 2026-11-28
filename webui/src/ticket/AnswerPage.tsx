import { Box, chakra, Heading } from "@chakra-ui/react"
import type { MouseEvent } from "react"
import { useLocation, useNavigate } from "react-router"
import { useConnectionContext } from "../connection"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { TicketDetail } from "../generated/server"
import { ticketHref, ticketPath } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { StateHeader } from "../page/StateHeader"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { useDevice } from "../useWide"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useDetailReady } from "../useReady"
import { AnswerForm } from "./AnswerForm"
import { AnswerPageFrame, BackButton } from "./AnswerPageFrame"
import { useTicketDetail, type FetchDetail } from "./detail"
import { recordSent } from "./sent"
import { StaleAnswer } from "./StaleAnswer"
import { askerLabel, EarlierRounds, Label } from "./TicketReading"
import { useAnswerSession } from "./useAnswerSession"

// What the page puts around the question, live or stale.
const around = (detail: TicketDetail) => ({
  lead: <Label>{askerLabel(detail.latest)}</Label>,
  children: <EarlierRounds detail={detail} />,
})

// Where a person answers one open question. Opened from the ticket page it sits on top of it, so
// leaving goes back one entry (the ticket page marks that with fromTicket state); opened any other
// way (deep link, reload, push tap) the entry below is not the ticket, so leaving replaces this one.
export function AnswerPage(props: { address: string; fetchDetail?: FetchDetail }) {
  // Keyed by address so a route change in place starts a fresh form, not the old ticket's question.
  return <AnswerPageFor key={props.address} {...props} />
}

function AnswerPageFor({ address, fetchDetail }: { address: string; fetchDetail?: FetchDetail }) {
  const conn = useConnectionContext()
  const navigate = useNavigate()
  const fromTicket = !!(useLocation().state as { fromTicket?: boolean } | null)?.fromTicket
  const { detail, notFound, source, refetch } = useTicketDetail(address, conn, fetchDetail)
  useDetailReady({ detail, notFound, source })

  // The keyboard leaves little height, so the header gives it to the scroll body. The footer stays.
  const keyboardOpen = useKeyboardOpen()
  const device = useDevice()
  const compact = keyboardOpen && device !== "desktop"

  const leave = () => (fromTicket ? navigate(-1) : navigate(ticketPath(address), { replace: true }))

  const { page, refuse } = useAnswerSession(detail, source)

  return (
    <DetailPage fill title={{ kind: "Answer question", name: detail?.title.trim() || address }}>
      <FileLinkProvider base={{ project: address.split(":")[0] }}>
        {notFound ? (
          <>
            <StateHeader title={address} />
            <EmptyState title="Ticket not found">{address} does not exist.</EmptyState>
          </>
        ) : detail ? (
          <>
            <Box
              data-mock-part="answer-header"
              display={compact ? "none" : "flex"}
              alignItems="center"
              gap="10px"
              py="12px"
              // The shell's floating Show sidebar button (40px at 16px) covers the start on a phone.
              ps={{ base: "50px", md: "0" }}
              borderBottomWidth="1px"
              borderColor="border"
            >
              <chakra.a
                data-mock-part="back-link"
                href={ticketHref(address)}
                color="text.muted"
                fontSize="15px"
                fontWeight="600"
                whiteSpace="nowrap"
                _hover={{ color: "text" }}
                onClick={(e: MouseEvent) => {
                  e.preventDefault()
                  leave()
                }}
              >
                ← Ticket
              </chakra.a>
              <Heading as="h1" fontSize="17px" fontWeight="600" flex="1" minW="0" truncate>
                Answer question
              </Heading>
            </Box>
            {page?.mode === "form" && (
              <AnswerForm
                detail={page.detail}
                onSent={(s) => {
                  recordSent(address, s)
                  leave()
                }}
                onStale={() => {
                  refuse()
                  refetch()
                }}
                {...around(page.detail)}
              />
            )}
            {page?.mode === "stale" &&
              (page.detail ? (
                <StaleAnswer
                  detail={page.detail}
                  banner={page.banner}
                  onBack={leave}
                  {...around(page.detail)}
                />
              ) : (
                <AnswerPageFrame banner={page.banner} footer={<BackButton onClick={leave} />} />
              ))}
          </>
        ) : (
          <>
            <StateHeader title={address} />
            <FullScreenLoader label="Loading ticket" />
          </>
        )}
      </FileLinkProvider>
    </DetailPage>
  )
}
