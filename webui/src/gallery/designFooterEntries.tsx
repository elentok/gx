import { Box } from "@chakra-ui/react"
import { useEffect, useRef, useState, type ReactNode } from "react"
import { ConnectionContext, type Connection } from "../connection"
import { Composer } from "../design/Composer"
import { FooterLine } from "../design/FooterLine"
import type { Answers } from "../ui/question-sheet/round"
import type { SessionInfo, SessionRoundCard } from "../generated/server"
import { DeviceContext, WideContext, type Device } from "../useWide"
import type { GalleryEntry } from "./registry"

const state = { connected: true }
const connection = {
  refresh: () => {},
  getState: () => state,
  subscribe: () => () => {},
} as unknown as Connection

const round: SessionRoundCard[] = [
  {
    label: "8",
    title: "Which store?",
    body: "SQLite or files?",
    kind: "options",
    options: [
      { id: "sqlite", label: "SQLite" },
      { id: "files", label: "Files" },
    ],
    recommended: "sqlite",
  },
  { label: "9", title: "Keep history?", body: "", kind: "yes-no" },
]
const answered = (n: number): Answers =>
  Object.fromEntries(round.slice(0, n).map((c) => [c.label, { choice: "sqlite" }]))

const session = (over: Partial<SessionInfo> = {}): SessionInfo =>
  ({
    id: "gallery-footer",
    project: "p",
    name: "design-epic",
    dir: "/x",
    harness: "claude",
    status: { state: "idle" },
    status_changed_at: "2026-01-01T00:00:00Z",
    run_started_at: "2026-01-01T00:00:00Z",
    unread: {},
    actionable: {},
    auto_advance: true,
    auto_queue: false,
    ...over,
  }) as SessionInfo

/** Clicks a button of the footer once mounted: the states the mock shows open. */
const Click = ({ label, children }: { label: string; children: ReactNode }) => {
  const root = useRef<HTMLDivElement>(null)
  useEffect(
    () => root.current?.querySelector<HTMLElement>(`[aria-label="${label}"]`)?.click(),
    [label],
  )
  return <div ref={root}>{children}</div>
}

function Footer({
  answers,
  open = false,
  countdown = false,
}: {
  answers: number
  open?: boolean
  countdown?: boolean
}) {
  const [menuOpen, setMenuOpen] = useState(open)
  const [deadline] = useState(() => new Date(Date.now() + 5000).toISOString())
  return (
    <Composer
      session={session(countdown ? { auto_advance_at: deadline } : {})}
      connected
      round={round}
      answers={answered(answers)}
      autoMenu={{ open: menuOpen, setOpen: setMenuOpen }}
    />
  )
}

const WIDTH: Record<Device, string> = { phone: "390px", tablet: "744px", desktop: "1000px" }

const footerCase = (
  label: string,
  device: Device,
  answers: number,
  opts: { open?: boolean; countdown?: boolean; note?: boolean; width?: string } = {},
) => {
  const footer = <Footer answers={answers} open={opts.open} countdown={opts.countdown} />
  return {
    label,
    node: (
      <DeviceContext.Provider value={device}>
        <WideContext.Provider value={device !== "phone"}>
          <ConnectionContext.Provider value={connection}>
            <Box
              w={opts.width ?? WIDTH[device]}
              minH="220px"
              display="flex"
              flexDirection="column"
              justifyContent="flex-end"
              borderWidth="1px"
              borderColor="border"
            >
              {opts.note ? <Click label="Note">{footer}</Click> : footer}
            </Box>
          </ConnectionContext.Provider>
        </WideContext.Provider>
      </DeviceContext.Provider>
    ),
  }
}

const kind = (tokens: number, dollars: number, price_per_million?: number) => ({
  tokens,
  dollars,
  price_per_million,
})
const model = (name: string, dollars: number, role: string, fallback_row?: string) => ({
  name,
  dollars,
  tokens: 1,
  role,
  fallback_row,
})

const costSession = (harness: string, models: ReturnType<typeof model>[], sub: number) =>
  session({
    harness,
    usage: {
      estimated_cost: 4.72,
      scope: harness === "codex" ? "thread" : "conversation",
      cost: {
        input: kind(1_200, 0.4, 3),
        cache_read: kind(2_000_000, 1.2, 0.3),
        cache_write: kind(50_000, 0.9, 3.75),
        output: kind(30_000, 2.22, 15),
        models,
        main_dollars: 4.72 - sub,
        subagent_dollars: sub,
        prices_read: "2026-01-01",
      },
    },
  })

const costCase = (label: string, device: Device, s: SessionInfo) => ({
  label,
  node: (
    <DeviceContext.Provider value={device}>
      <WideContext.Provider value={device !== "phone"}>
        <ConnectionContext.Provider value={connection}>
          <Box w={WIDTH[device]} minH="520px" display="flex" alignItems="flex-end">
            <Click label="Cost details">
              <Box w={WIDTH[device]}>
                <FooterLine session={{ ...s, context_ceiling: 200_000 }} />
              </Box>
            </Click>
          </Box>
        </ConnectionContext.Provider>
      </WideContext.Provider>
    </DeviceContext.Provider>
  ),
})

/** The three states of the cost popover mock, next to the context popover cases. */
const costEntries: GalleryEntry[] = [
  {
    name: "CostPopover",
    cases: [
      costCase(
        "cost-popover-claude-one-model",
        "desktop",
        costSession("claude", [model("claude-opus-4-7", 4.72, "both")], 0),
      ),
      costCase(
        "cost-popover-claude-subagents-720",
        "tablet",
        costSession(
          "claude",
          [
            model("claude-opus-4-7", 3.5, "main"),
            model("claude-sonnet-4-5", 1.22, "subagent", "claude-sonnet-4-6"),
          ],
          1.22,
        ),
      ),
      costCase(
        "narrow-claude-subagents",
        "phone",
        costSession(
          "claude",
          [
            model("claude-opus-4-7", 3.5, "main"),
            model("claude-sonnet-4-5", 1.22, "subagent", "claude-sonnet-4-6"),
          ],
          1.22,
        ),
      ),
      costCase(
        "cost-popover-codex",
        "desktop",
        costSession("codex", [model("gpt-5.5", 4.72, "")], 0),
      ),
    ],
  },
]

/** One case per state of mock 09-design-phone-footer, named as the mock names it. */
export const designFooterEntries: GalleryEntry[] = [
  ...costEntries,
  {
    name: "DesignFooter",
    cases: [
      footerCase("design-phone-footer-empty", "phone", 0),
      footerCase("design-phone-footer-answered", "phone", 1),
      footerCase("design-phone-footer-note", "phone", 1, { note: true }),
      footerCase("design-phone-footer-auto", "phone", 1, { open: true }),
      footerCase("design-phone-footer-countdown", "phone", 2, { countdown: true }),
      footerCase("design-phone-footer-320", "phone", 1, { width: "320px" }),
      footerCase("design-phone-footer-320-countdown", "phone", 2, {
        countdown: true,
        width: "320px",
      }),
      footerCase("design-tablet-footer", "tablet", 1),
      footerCase("design-tablet-footer-countdown", "tablet", 2, { countdown: true }),
    ],
  },
]
