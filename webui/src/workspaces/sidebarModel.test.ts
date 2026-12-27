import { describe, expect, it } from "vitest"
import {
  CardKindDesign,
  CardKindFollowUps,
  CardKindImplementation,
  CardKindOneOff,
  type ChatDraftRow,
  type DesignDraftRow,
  SectionDesigning,
  SectionFinished,
  SectionImplementing,
  SectionNeedsYou,
  SectionOnHold,
  SectionReadyToQueue,
  WorkKindDesign,
  WorkKindImplementation,
  type EpicListRow,
  type SessionInfo,
  type SessionPlacement,
  type WorkspaceView,
} from "../generated/server"
import { session } from "../agents/agentsTestKit"
import {
  agentNavId,
  buildSidebar,
  NEEDS_YOU,
  parseNavId,
  projectGroups,
  rowItemKind,
  rowNavId,
  sidebarEntries,
  viewOfWorkspace,
} from "./sidebarModel"

import type { FollowUpList, FollowUpRow } from "../generated/followuplist"

const legacy = (sort: string) => viewOfWorkspace({ sort })

describe("judge rows", () => {
  const fu = (address: string, project: string, over: Partial<FollowUpRow> = {}): FollowUpRow => ({
    address,
    project,
    title: `T ${address}`,
    state: "asking",
    ...over,
  })
  const followUps = {
    asking: [fu("p:follow-ups/01", "p")],
    failed: [
      fu("q:follow-ups/02", "q", { state: "failed" }),
      fu("p:follow-ups/07", "p", { state: "failed" }),
      fu("q:follow-ups/08", "q", { state: "failed" }),
    ],
    judging: [fu("p:follow-ups/03", "p", { state: "judging" })],
    waiting: [
      fu("p:follow-ups/04", "p", { state: "waiting", waiting_on: ["p:blog"] }),
      fu("p:follow-ups/05", "p", { state: "waiting", waiting_on: ["p:shop", "p:blog"] }),
      fu("r:follow-ups/06", "r", { state: "waiting" }),
    ],
  } as FollowUpList
  const build = (over: Partial<Parameters<typeof buildSidebar>[0]> = {}) =>
    buildSidebar({
      ...base,
      rows: [row("p:a", { name: "A", project: "p" }), row("p:b", { name: "B", project: "p" })],
      sessions: [],
      placements: [],
      followUps,
      ...over,
    })

  it("lists judging rows, then one row per project and omits questions", () => {
    const m = build()
    expect(m.judges.map((j) => [j.title, j.words, j.tone, j.failed])).toEqual([
      ["T p:follow-ups/03", "Judging", "running", undefined],
      ["2 follow-ups failed", "Failed", "paused", undefined],
      ["2 follow-ups waiting for blog and 1 more", "Queued", "paused", 1],
      ["1 follow-up waiting", "Queued", "muted", undefined],
    ])
    expect(m.judges.map((j) => j.project)).toEqual(["p", "q", "p", "r"])
    expect(m.judges.map((j) => j.href)).toEqual([
      "#/follow-ups?item=p%3Afollow-ups%2F03",
      "#/follow-ups?project=q",
      "#/follow-ups?project=p",
      "#/follow-ups?project=r",
    ])
    expect(m.judges.every((j) => j.group === undefined)).toBe(true)
  })

  it("has no row per failed follow-up", () => {
    expect(build().judges.some((j) => j.title.startsWith("T q:"))).toBe(false)
  })

  it("reads a paced waiting follow-up like any other waiting one", () => {
    const paced = {
      ...followUps,
      waiting: followUps.waiting.map((r) => ({
        ...r,
        pace_cause: "hourly-limit" as const,
        next_start: "2026-11-28T22:05:00Z",
      })),
    }
    expect(build({ followUps: paced }).judges).toEqual(build().judges)
  })

  it("is the same in every workspace and stays out of rows, held and entries", () => {
    const a = build()
    const b = build({ workspace: "Work" })
    expect(b.judges).toEqual(a.judges)
    expect(a.judges.some((j) => "number" in j)).toBe(false)
    expect(a.rows.map((r) => r.title)).toEqual(["A", "B"])
    expect(a.held).toEqual([])
    expect(sidebarEntries(a).length).toBe(2)
  })

  it("sits in its project's group in the By project sort, before the epics", () => {
    const m = build({ view: legacy("project") })
    expect(m.judges.find((j) => j.key === "waiting:r")!.words).toBe("Queued")
    expect(
      projectGroups(m).map((g) => [g.group, g.judges.length, g.rows.map((r) => r.title)]),
    ).toEqual([
      ["p", 2, ["A", "B"]],
      ["q", 1, []],
      ["r", 1, []],
    ])
  })
})

describe("line 2 parts", () => {
  const fu = (address: string, project: string, state: string): FollowUpRow =>
    ({ address, project, title: `T ${address}`, state }) as FollowUpRow
  const build = (sort: string) =>
    buildSidebar({
      ...base,
      view: legacy(sort),
      rows: [
        row("p:a", { name: "A", status_words: "Idle" }),
        row("p:quiet", { name: "Quiet", status_words: "" }),
        row("p:held", { name: "Held", section: SectionOnHold }),
      ],
      sessions: [session("s1", "", { name: "talk" })],
      placements: [place("s1", "chat", { workspace: "Default" })],
      drafts: [
        {
          id: "d1",
          label: "Dr",
          project: "p",
          slug: "d1",
          edited_at: "2026-01-02T00:00:00Z",
          workspace: "Default",
          member_key: "draft/d1",
        },
      ],
      followUps: {
        asking: [],
        failed: [fu("p:follow-ups/01", "p", "failed")],
        judging: [],
        waiting: [fu("p:follow-ups/02", "p", "waiting")],
      } as unknown as FollowUpList,
    })
  const flags = (s: ReturnType<typeof build>) => ({
    a: s.rows.find((r) => r.title === "A")!.line2,
    quiet: s.rows.find((r) => r.title === "Quiet")!.line2,
    chat: s.rows.find((r) => r.title === "talk")!.line2,
    draft: s.rows.find((r) => r.title === "Dr")!,
    held: s.held[0],
    judges: s.judges.map((j) => j.line2),
  })
  const both = { status: true, project: true }

  it.each(["needs-you", "name", "activity"])("%s shows status and project", (sort) => {
    const f = flags(build(sort))
    expect(f.a).toEqual(both)
    expect(f.quiet).toEqual({ status: false, project: true })
    expect(f.chat.project).toBe(false)
    expect(f.draft.project).toBe("p")
    expect(f.draft.status.words).toBe("Draft")
    expect(f.draft.line2).toEqual(both)
    expect(f.held.line2).toEqual(both)
    expect(f.held.project).toBe("p")
    expect(f.judges).toEqual([both])
  })

  it("By project shows status only on main and judge rows, both on held rows", () => {
    const f = flags(build("project"))
    expect(f.a).toEqual({ status: true, project: false })
    expect(f.held.line2).toEqual(both)
    expect(f.judges).toEqual([{ status: true, project: false }])
  })

  it("By status shows project only on main rows", () => {
    const s = build("status")
    const f = flags(s)
    expect(f.a).toEqual({ status: false, project: true })
    expect(f.chat).toEqual({ status: false, project: false })
    expect(s.rows.find((r) => r.title === "talk")!.project).toBe("")
    expect(f.held.line2).toEqual(both)
    expect(f.judges).toEqual([both])
  })
})

describe("parseNavId", () => {
  it.each([
    ["row", rowNavId("p:a-epic")],
    ["agent", agentNavId("p:a-epic")],
  ] as const)("reads a %s id back", (kind, id) => {
    expect(parseNavId(id)).toEqual({ kind, key: "p:a-epic" })
  })

  it.each(["section:other", "row", ""])("gives undefined for %o", (id) => {
    expect(parseNavId(id)).toBeUndefined()
  })
})

describe("rowItemKind", () => {
  it.each(["chat", "design", "draft", "chat-draft"] as const)("keeps %s", (kind) => {
    expect(rowItemKind(kind)).toBe(kind)
  })
  it.each(["implementation", "followups", "oneoff"] as const)("treats %s as an epic", (kind) => {
    expect(rowItemKind(kind)).toBe("epic")
  })
})

const row = (address: string, over: Partial<EpicListRow>): EpicListRow =>
  ({
    address,
    project: "p",
    name: address,
    kind: "loop",
    state: "idle",
    done: 1,
    total: 4,
    queued: false,
    queueable: false,
    workspace: "Default",
    card_kind: CardKindImplementation,
    section: SectionImplementing,
    status_words: "Idle",
    ...over,
  }) as EpicListRow

const base = { workspace: "Default" }
const place = (
  session: string,
  kind: string,
  extra: Partial<SessionPlacement> = {},
): SessionPlacement => ({ session, kind, ...extra })

describe("buildSidebar", () => {
  it.each([
    ["queueable", {}, "ready"],
    ["held", { section: SectionOnHold }, "muted"],
    ["waiting on an epic", { waiting_on_epic: true }, "muted"],
    ["still branching", { working: true }, "running"],
  ])("a ready epic that is %s has the %s tone", (_name, over, tone) => {
    const r = row("p:r", { state: "ready", section: SectionReadyToQueue, ...over })
    const s = buildSidebar({ ...base, rows: [r], sessions: [], placements: [] })
    expect([...s.rows, ...s.held][0].status.tone).toBe(tone)
  })

  it.each([
    ["Merged", {}, "done"],
    ["Designed", { card_kind: "design" }, "muted"],
    ["Merged", { section: SectionNeedsYou }, "waiting"],
  ] as const)("a finished row reading %s with %o has the %s tone", (words, over, tone) => {
    const r = row("p:f", { state: "finished", section: "finished", status_words: words, ...over })
    const s = buildSidebar({ ...base, rows: [r], sessions: [], placements: [] })
    expect(s.rows[0].status.tone).toBe(tone)
  })

  it("a Waiting epic reads Waiting, muted, with the blocker title, and sorts as idle", () => {
    const blockers = [{ name: "A" }, { name: "B" }]
    const waiting = row("p:w", {
      waiting_on_epic: true,
      blockers,
      status_words: "Waiting on gx:old/03 and 1 more",
    })
    const s = buildSidebar({ ...base, rows: [waiting], sessions: [], placements: [] })
    expect(s.rows[0].status).toEqual({
      words: "Waiting",
      tone: "muted",
      title: "Waiting on gx:old/03 and 1 more",
    })
    expect(s.rows[0].status.words).not.toBe(NEEDS_YOU)
    expect(s.rows[0].status.tone).not.toBe("running")
  })

  it.each(["needs-you", "name", "activity", "project", "status"])(
    "a Starred card keeps its order, group and section under %s",
    (sort) => {
      const mk = (starred: boolean) =>
        buildSidebar({
          ...base,
          rows: [
            row("p:a", { name: "Alpha" }),
            row("p:b", { name: "Beta", section: SectionNeedsYou, ...(starred ? { starred } : {}) }),
            row("p:c", { name: "Gamma" }),
          ],
          sessions: [],
          placements: [],
          view: legacy(sort),
        })
      const plain = mk(false)
      const marked = mk(true)
      const strip = (m: ReturnType<typeof mk>) => m.rows.map(({ starred: _s, ...r }) => r)
      expect(strip(marked)).toEqual(strip(plain))
      expect(marked.rows.find((r) => r.key.includes("p:b"))?.starred).toBe(true)
      expect(plain.rows.some((r) => r.starred)).toBe(false)
      expect(marked.rows.flatMap((r) => r.agents).some((a) => "starred" in a)).toBe(false)
    },
  )

  it("a Needs you row still reads Needs you", () => {
    const s = buildSidebar({
      ...base,
      rows: [row("p:n", { section: SectionNeedsYou })],
      sessions: [],
      placements: [],
    })
    expect(s.rows[0].status).toEqual({ words: NEEDS_YOU, tone: "waiting" })
  })

  it("a Design row reads the server's flag and word, never its sessions", () => {
    const placements = [place("d1", "epic", { epic: "p:d" })]
    const working = session("d1", "p", { status: { state: "working" } } as never)
    const design: Partial<EpicListRow> = {
      card_kind: CardKindDesign,
      section: SectionDesigning,
      status_words: "Designing",
    }
    const idleRow = [row("p:d", design)]
    const s = buildSidebar({ ...base, rows: idleRow, sessions: [working], placements })
    expect(s.rows[0].status).toEqual({ words: "Designing", tone: "muted" })
    const flagged = [row("p:d", { ...design, working: true, working_word: "Charting" })]
    const idle = session("d1", "p", { status: { state: "idle" } } as never)
    const s2 = buildSidebar({ ...base, rows: flagged, sessions: [idle], placements })
    expect(s2.rows[0].status).toEqual({ words: "Charting", tone: "running" })
  })

  it("a card's arc follows work_kind, never card_kind", () => {
    const arcOf = (over: Partial<EpicListRow>) =>
      buildSidebar({ ...base, rows: [row("p:x", over)], sessions: [], placements: [] }).rows[0].arc
    const design: Partial<EpicListRow> = { card_kind: CardKindDesign, section: SectionDesigning }
    expect(arcOf({ ...design, working: true, work_kind: WorkKindDesign })).toBe("kind.design.fg")
    // The joined card at Branch: implementation card, Design still working.
    expect(
      arcOf({ card_kind: CardKindImplementation, working: true, work_kind: WorkKindDesign }),
    ).toBe("kind.design.fg")
    expect(arcOf({ working: true, work_kind: WorkKindImplementation })).toBeUndefined()
    expect(arcOf({ ...design, work_kind: WorkKindDesign })).toBeUndefined()
  })

  it("a working card shows its bare working word", () => {
    const rows = [
      row("p:a", { working: true, working_word: "Fixing CI" }),
      row("p:b", { working: true, working_word: "Writing PR text" }),
    ]
    const s = buildSidebar({ ...base, rows, sessions: [], placements: [] })
    expect(s.rows.map((r) => r.status)).toEqual([
      { words: "Fixing CI", tone: "running" },
      { words: "Writing PR text", tone: "running" },
    ])
  })

  it("marks a chat, a Design and a server-flagged epic unread; a Queue agent never is", () => {
    const unread = { unread: { unread: true } }
    const rows = [
      row("p:d", { card_kind: CardKindDesign, section: SectionDesigning }),
      row("p:e", { unread: true }),
      row("p:f", {}),
    ]
    const sessions = [
      session("chat", "p", { ...unread, design: false }),
      session("d1", "p", { ...unread, design: true }),
      session("q1", "p", { ...unread, queue: true }),
    ]
    const placements = [
      place("chat", "chat", { workspace: "Default" }),
      place("d1", "epic", { epic: "p:d" }),
      place("q1", "epic", { epic: "p:e" }),
    ]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    const unreadOf = (t: string) => s.rows.find((r) => r.title === t)?.unread
    expect(unreadOf("chat")).toBe(true)
    expect(unreadOf("p:d")).toBe(true)
    expect(unreadOf("p:e")).toBe(true)
    expect(unreadOf("p:f")).toBeUndefined()
    expect(s.rows.find((r) => r.title === "p:e")?.agents[0].unread).toBeUndefined()
  })

  it("makes one row per Design and epic, with a joined card as the Design row", () => {
    const rows = [
      row("p:a", {
        card_kind: CardKindDesign,
        section: SectionDesigning,
        addresses: ["p:a", "p:a-impl"],
      }),
      row("p:b", {}),
      row("p:c", { card_kind: CardKindOneOff, workspace: "" }),
      row("p:d", { card_kind: CardKindFollowUps, workspace: "" }),
    ]
    const s = buildSidebar({ ...base, rows, sessions: [], placements: [] })
    expect(s.rows.map((r) => [r.key, r.kind])).toEqual([
      ["p:a", "design"],
      ["p:b", "implementation"],
    ])
  })

  it("gives card rows, and only them, each epic address once", () => {
    const rows = [
      row("p:a", {
        card_kind: CardKindDesign,
        section: SectionDesigning,
        addresses: ["p:a-impl", "p:a"],
      }),
      row("p:b", {}),
      row("p:h", { section: SectionOnHold, addresses: ["p:h"] }),
    ]
    const sessions = [session("c", "p")]
    const placements = [place("c", "chat", { workspace: "Default" })]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(Object.fromEntries([...s.rows, ...s.held].map((r) => [r.key, r.addresses]))).toEqual({
      "p:a": ["p:a", "p:a-impl"],
      "p:b": ["p:b"],
      "p:h": ["p:h"],
      c: undefined,
    })
  })

  it("nests agents under their epic", () => {
    const rows = [row("p:a", { addresses: ["p:a"] }), row("p:b", {})]
    const sessions = [session("s1", "p", { name: "q", queue: true }), session("s2", "p")]
    const placements = [place("s1", "epic", { epic: "p:a" }), place("s2", "epic", { epic: "p:b" })]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(s.rows[0].agents.map((a) => a.id)).toEqual(["s1"])
    expect(s.rows[1].agents.map((a) => a.id)).toEqual(["s2"])
  })

  it("flags a Fix agent only; a Queue agent and a chat are not", () => {
    const rows = [row("p:a", { addresses: ["p:a"] })]
    const sessions = [
      session("s1", "p", { name: "fixer", fix_of: "p:a/03" }),
      session("s2", "p", { name: "q", queue: true }),
      session("s3", "p"),
    ]
    const placements = [
      place("s1", "epic", { epic: "p:a" }),
      place("s2", "epic", { epic: "p:a" }),
      place("s3", "other"),
    ]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(Object.fromEntries(s.rows[0].agents.map((a) => [a.id, a.fix]))).toEqual({
      s1: true,
      s2: false,
    })
    expect(s.other[0].fix).toBe(false)
  })

  it("carries each agent's session, nested and Other, a Fix agent too", () => {
    const rows = [row("p:a", { addresses: ["p:a"] })]
    const sessions = [
      session("s1", "p", { name: "fixer", fix_of: "p:a/03" }),
      session("s2", "p", { name: "q", queue: true }),
      session("s3", "p"),
    ]
    const placements = [
      place("s1", "epic", { epic: "p:a" }),
      place("s2", "epic", { epic: "p:a" }),
      place("s3", "other"),
    ]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(s.rows[0].agents.map((a) => a.session)).toEqual([sessions[0], sessions[1]])
    expect(s.other[0].session).toBe(sessions[2])
  })

  it("maps Needs you, Working and dimmed server words", () => {
    const rows = [
      row("p:a", { section: SectionNeedsYou }),
      row("p:b", { state: "running", working: true }),
      row("p:c", { section: SectionFinished, status_words: "Finished" }),
    ]
    const s = buildSidebar({ ...base, rows, sessions: [], placements: [] })
    expect(s.rows.map((r) => r.status)).toEqual([
      { words: "Needs you", tone: "waiting" },
      { words: "Working", tone: "running" },
      { words: "Finished", tone: "muted" },
    ])
  })

  it("lists a held row apart, flagged held, without a number", () => {
    const rows = [row("p:a", {}), row("p:h", { section: SectionOnHold, status_words: "Finished" })]
    const s = buildSidebar({ ...base, rows, sessions: [], placements: [] })
    expect(s.rows.map((r) => r.key)).toEqual(["p:a"])
    expect(s.held).toMatchObject([{ key: "p:h", held: true, status: { words: "Finished" } }])
    expect(s.held[0].number).toBeUndefined()
  })

  it("shows only the active workspace's rows and chats", () => {
    const rows = [row("p:a", {}), row("p:x", { workspace: "Other ws" })]
    const sessions = [session("c1", "p", { name: "mine" }), session("c2", "p", { name: "theirs" })]
    const placements = [
      place("c1", "chat", { workspace: "Default" }),
      place("c2", "chat", { workspace: "Other ws" }),
    ]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(s.rows.map((r) => r.key)).toEqual(["c1", "p:a"])
  })

  it("names chats, gives them no ring and maps their status", () => {
    const sessions = [
      session("c1", "p", { name: "talk", status: { state: "working" } }),
      session("c2", "p", { actionable: { reason: "Pick" } }),
    ]
    const placements = [
      place("c1", "chat", { workspace: "Default" }),
      place("c2", "chat", { workspace: "Default" }),
    ]
    const s = buildSidebar({ ...base, rows: [], sessions, placements })
    expect(s.rows).toMatchObject([
      { title: "c2", kind: "chat", status: { words: "Needs you", tone: "waiting" } },
      { title: "talk", kind: "chat", status: { words: "Working", tone: "running" } },
    ])
    expect(s.rows[0].ring).toBeUndefined()
  })

  it("keeps an old Triage session out of the chat rows: it sits under Other and opens its Agents page", () => {
    const sessions = [session("t1", "p", { flow: "triage", flow_key: "p" })]
    const s = buildSidebar({ ...base, rows: [], sessions, placements: [place("t1", "other")] })
    expect(s.rows).toEqual([])
    expect(s.other.map((a) => a.id)).toEqual(["t1"])
    expect(s.other[0].href).toBe("#/agents/t1")
  })

  it("numbers only own rows, 1 to 9", () => {
    const rows = Array.from({ length: 11 }, (_, i) => row(`p:e${i}`, {}))
    rows.push(row("p:h", { section: SectionOnHold }))
    const sessions = [session("s1", "p", { queue: true }), session("o1", "p")]
    const placements = [place("s1", "epic", { epic: "p:e0" }), place("o1", "other")]
    const s = buildSidebar({ ...base, rows, sessions, placements })
    expect(s.rows.map((r) => r.number)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, undefined, undefined])
    expect(s.rows[0].agents[0].id).toBe("s1")
    expect("number" in s.rows[0].agents[0]).toBe(false)
    expect(s.held[0].number).toBeUndefined()
    expect(s.other.map((a) => a.id)).toEqual(["o1"])
  })

  describe("sort", () => {
    const keys = (rs: { key: string }[]) => rs.map((r) => r.key)

    it("needs-you puts Needs you first, then names case-insensitively with ties in server order", () => {
      const rows = [
        row("p:b", { name: "beta" }),
        row("p:A", { name: "Alpha" }),
        row("p:n", { name: "zed", section: SectionNeedsYou }),
        row("p:a2", { name: "alpha" }),
      ]
      const sessions = [session("c1", "p", { name: "Aardvark" })]
      const placements = [place("c1", "chat", { workspace: "Default" })]
      const s = buildSidebar({ ...base, rows, sessions, placements })
      expect(keys(s.rows)).toEqual(["p:n", "c1", "p:A", "p:a2", "p:b"])
      expect(s.rows.map((r) => r.number)).toEqual([1, 2, 3, 4, 5])
    })

    it("unknown sort reads as needs-you", () => {
      const rows = [row("p:a", { name: "a" }), row("p:n", { name: "z", section: SectionNeedsYou })]
      expect(
        keys(
          buildSidebar({ ...base, rows, sessions: [], placements: [], view: legacy("bogus") }).rows,
        ),
      ).toEqual(["p:n", "p:a"])
    })

    it("name ignores Needs you", () => {
      const rows = [row("p:n", { name: "z", section: SectionNeedsYou }), row("p:a", { name: "a" })]
      expect(
        keys(
          buildSidebar({ ...base, rows, sessions: [], placements: [], view: legacy("name") }).rows,
        ),
      ).toEqual(["p:a", "p:n"])
    })

    it("activity is newest first, no time last by name, and counts a Design's session time", () => {
      const rows = [
        row("p:old", { last_activity_at: "2026-01-01T00:00:00Z" }),
        row("p:none", { name: "none" }),
        row("p:design", { card_kind: CardKindDesign, section: SectionDesigning }),
        row("p:also", { name: "also" }),
      ]
      const sessions = [
        session("d1", "p", { status_changed_at: "2026-03-01T00:00:00Z" } as never),
        session("c1", "p", { status_changed_at: "2026-02-01T00:00:00Z" } as never),
      ]
      const placements = [
        place("d1", "epic", { epic: "p:design" }),
        place("c1", "chat", { workspace: "Default" }),
      ]
      const s = buildSidebar({ ...base, rows, sessions, placements, view: legacy("activity") })
      expect(keys(s.rows)).toEqual(["p:design", "c1", "p:old", "p:also", "p:none"])
    })

    it("activity orders a held row by its session when newer than its card", () => {
      const rows = [
        row("p:h1", { section: SectionOnHold, last_activity_at: "2026-01-01T00:00:00Z" }),
        row("p:h2", { section: SectionOnHold, last_activity_at: "2026-02-01T00:00:00Z" }),
      ]
      const sessions = [session("s1", "p", { status_changed_at: "2026-03-01T00:00:00Z" } as never)]
      const placements = [place("s1", "epic", { epic: "p:h1" })]
      const s = buildSidebar({ ...base, rows, sessions, placements, view: legacy("activity") })
      expect(keys(s.held)).toEqual(["p:h1", "p:h2"])
    })

    it("sorts nested agents and Other", () => {
      const rows = [row("p:a", {})]
      const sessions = [
        session("s1", "p", { name: "b" }),
        session("s2", "p", { name: "a", actionable: { reason: "Pick" } }),
        session("o1", "p", { name: "y" }),
        session("o2", "p", { name: "x" }),
      ]
      const placements = [
        place("s1", "epic", { epic: "p:a" }),
        place("s2", "epic", { epic: "p:a" }),
        place("o1", "other"),
        place("o2", "other"),
      ]
      const s = buildSidebar({ ...base, rows, sessions, placements, view: legacy("name") })
      expect(s.rows[0].agents.map((a) => a.id)).toEqual(["s2", "s1"])
      expect(s.other.map((a) => a.id)).toEqual(["o2", "o1"])
    })

    it("By project groups rows and chats by their project", () => {
      const rows = [
        row("z:a", { project: "zed", name: "a" }),
        row("b:b", { project: "bee", name: "b" }),
        row("b:a", { project: "bee", name: "a" }),
      ]
      const sessions = [session("c1", "bee", { name: "chat" })]
      const placements = [place("c1", "chat", { workspace: "Default" })]
      const s = buildSidebar({ ...base, rows, sessions, placements, view: legacy("project") })
      expect(s.rows.map((r) => [r.group, r.key])).toEqual([
        ["bee", "b:a"],
        ["bee", "b:b"],
        ["bee", "c1"],
        ["zed", "z:a"],
      ])
    })

    it("By status groups rows per status: Needs you, Working, then the rest", () => {
      const rows = [
        row("p:a", { status_words: "Idle" }),
        row("p:b", { section: SectionNeedsYou }),
        row("p:c", { status_words: "Blocked" }),
      ]
      const s = buildSidebar({
        ...base,
        rows,
        sessions: [],
        placements: [],
        view: legacy("status"),
      })
      expect(s.rows.map((r) => [r.group, r.key])).toEqual([
        ["Needs you", "p:b"],
        ["Blocked", "p:c"],
        ["Idle", "p:a"],
      ])
    })

    it("By status ranks every working row together, by flag not word", () => {
      const rows = [
        row("p:idle", { status_words: "Designing" }),
        row("p:wd", { working: true, working_word: "Designing" }),
        row("p:ch", { working: true, working_word: "Charting" }),
        row("p:w", { working: true }),
        row("p:n", { section: SectionNeedsYou }),
      ]
      const sessions = [session("c1", "p", { name: "chat", status: { state: "working" } } as never)]
      const placements = [place("c1", "chat", { workspace: "Default" })]
      const s = buildSidebar({ ...base, rows, sessions, placements, view: legacy("status") })
      expect(s.rows.map((r) => [r.group, r.key])).toEqual([
        ["Needs you", "p:n"],
        ["Charting", "p:ch"],
        ["Designing", "p:wd"],
        ["Working", "c1"],
        ["Working", "p:w"],
        ["Designing", "p:idle"],
      ])
    })

    it("other Sorts leave rows ungrouped", () => {
      const s = buildSidebar({
        ...base,
        rows: [row("p:a", {})],
        sessions: [],
        placements: [],
        view: legacy("name"),
      })
      expect(s.rows[0].group).toBeUndefined()
    })

    describe("nested agents, Other and On hold under every Sort", () => {
      const at = (iso: string) => ({ status_changed_at: iso }) as Partial<SessionInfo>
      const ids = (xs: { id: string }[]) => xs.map((x) => x.id)
      const agentFixture = () => {
        const sessions = [
          session("a-none", "p", { name: "m", ...at("") }),
          session("b-old", "p", { name: "z", ...at("2026-01-01T00:00:00Z") }),
          session("c-new", "p", { name: "n", ...at("2026-02-01T00:00:00Z") }),
          session("d-need", "p", { name: "q", actionable: { reason: "Pick" }, ...at("") }),
        ]
        const ep = (id: string) => place(id, "epic", { epic: "p:a" })
        const oth = (id: string) => place(id, "other")
        return {
          rows: [row("p:a", {})],
          sessions,
          nested: sessions.map((s) => ep(s.id)),
          other: sessions.map((s) => oth(s.id)),
        }
      }
      const expected = {
        activity: ["c-new", "b-old", "a-none", "d-need"],
        name: ["a-none", "c-new", "d-need", "b-old"],
        "needs-you": ["d-need", "a-none", "c-new", "b-old"],
      }

      for (const sort of ["activity", "name", "needs-you"] as const) {
        it(`${sort}: nested agents and Other share one order, no-time rows included`, () => {
          const f = agentFixture()
          const s = buildSidebar({
            ...base,
            rows: f.rows,
            sessions: f.sessions,
            placements: f.nested,
            view: legacy(sort),
          })
          expect(ids(s.rows[0].agents)).toEqual(expected[sort])
          const o = buildSidebar({
            ...base,
            rows: [],
            sessions: f.sessions,
            placements: f.other,
            view: legacy(sort),
          })
          expect(ids(o.other)).toEqual(expected[sort])
        })

        it(`${sort}: On hold rows sort by the same rule, with and without a time`, () => {
          const rows = [
            row("p:h-none", { name: "mid", section: SectionOnHold }),
            row("p:h-old", {
              name: "zed",
              section: SectionOnHold,
              last_activity_at: "2026-01-01T00:00:00Z",
            }),
            row("p:h-new", {
              name: "alpha",
              section: SectionOnHold,
              last_activity_at: "2026-02-01T00:00:00Z",
            }),
          ]
          const s = buildSidebar({
            ...base,
            rows,
            sessions: [],
            placements: [],
            view: legacy(sort),
          })
          expect(keys(s.held)).toEqual(
            sort === "activity"
              ? ["p:h-new", "p:h-old", "p:h-none"]
              : ["p:h-new", "p:h-none", "p:h-old"],
          )
          expect(s.held.every((r) => r.number === undefined && r.agents.length === 0)).toBe(true)
        })
      }
    })

    it("a Design row opens the Design page, an epic its title link", () => {
      const rows = [row("p:a", { card_kind: CardKindDesign, section: SectionDesigning })]
      expect(buildSidebar({ ...base, rows, sessions: [], placements: [] }).rows[0].href).toBe(
        "#/d/p:a",
      )
    })
  })

  it("lists Other sessions the same contents in every workspace", () => {
    const sessions = [session("o1", "p")]
    const placements = [place("o1", "other")]
    const a = buildSidebar({ ...base, rows: [], sessions, placements })
    const b = buildSidebar({ ...base, workspace: "Elsewhere", rows: [], sessions, placements })
    expect(a.other).toEqual(b.other)
    expect(a.other).toHaveLength(1)
  })
})

describe("buildSidebar Design drafts", () => {
  const draft = (
    id: string,
    label: string,
    over: Partial<DesignDraftRow> = {},
  ): DesignDraftRow => ({
    id,
    label,
    project: "p",
    slug: id,
    edited_at: "2026-01-02T00:00:00Z",
    workspace: "Default",
    member_key: `draft/${id}`,
    ...over,
  })
  const drafts = [
    draft("d-beta", "Beta"),
    draft("d-alpha", "Alpha", { project: "z", edited_at: "2026-01-01T00:00:00Z" }),
    draft("d-away", "Away", { workspace: "Work" }),
  ]
  const rows = [
    row("p:blog", { name: "Blog", section: SectionNeedsYou, status_words: "Waiting" }),
    row("p:mid", { name: "Mid", project: "q", last_activity_at: "2026-01-04T00:00:00Z" }),
  ]
  const chat = session("c1", "p", {
    name: "Chat",
    status: { state: "working" },
    status_changed_at: "2025-12-31T00:00:00Z",
  } as never)
  const input = {
    ...base,
    rows,
    drafts,
    sessions: [chat],
    placements: [place("c1", "chat", { workspace: "Default" })],
  }
  const titles = (sort: string) =>
    buildSidebar({ ...input, view: legacy(sort) }).rows.map((r) => r.title)

  it("builds a draft row for the active workspace only", () => {
    const s = buildSidebar(input)
    const beta = s.rows.find((r) => r.kind === "draft" && r.title === "Beta")
    expect(beta).toMatchObject({
      key: "draft/d-beta",
      href: "#/drafts/d-beta",
      status: { words: "Draft", tone: "muted" },
      agents: [],
    })
    expect(beta?.ring).toBeUndefined()
    expect(s.rows.some((r) => r.title === "Away")).toBe(false)
    expect(s.held.some((r) => r.kind === "draft")).toBe(false)
  })

  it("reads no drafts when the snapshot has none", () => {
    expect(buildSidebar({ ...input, drafts: undefined }).rows.map((r) => r.title)).toEqual([
      "Blog",
      "Chat",
      "Mid",
    ])
  })

  it("never reads Needs you or Working, even beside a busy session", () => {
    const s = buildSidebar(input)
    for (const r of s.rows.filter((r) => r.kind === "draft"))
      expect(r.status).toEqual({ words: "Draft", tone: "muted" })
  })

  it.each([
    ["needs-you", ["Blog", "Alpha", "Beta", "Chat", "Mid"]],
    ["name", ["Alpha", "Beta", "Blog", "Chat", "Mid"]],
    ["activity", ["Mid", "Beta", "Alpha", "Chat", "Blog"]],
    ["project", ["Beta", "Blog", "Chat", "Mid", "Alpha"]],
    ["status", ["Blog", "Chat", "Alpha", "Beta", "Mid"]],
  ])("sorts a draft under %s", (sort, expected) => {
    expect(titles(sort)).toEqual(expected)
  })

  it("groups a draft by its project and by Draft", () => {
    const groupOf = (sort: string) =>
      Object.fromEntries(
        buildSidebar({ ...input, view: legacy(sort) })
          .rows.filter((r) => r.kind === "draft")
          .map((r) => [r.title, r.group]),
      )
    expect(groupOf("project")).toEqual({ Alpha: "z", Beta: "p" })
    expect(groupOf("status")).toEqual({ Alpha: "Draft", Beta: "Draft" })
  })

  it("numbers drafts with the other own rows, contiguously", () => {
    const s = buildSidebar({ ...input, view: legacy("name") })
    expect(s.rows.map((r) => r.number)).toEqual([1, 2, 3, 4, 5])
  })

  describe("chat drafts", () => {
    const chatDraft = (
      id: string,
      label: string,
      over: Partial<ChatDraftRow> = {},
    ): ChatDraftRow => ({
      id,
      label,
      project: "p",
      harness: "claude",
      edited_at: "2026-01-02T00:00:00Z",
      workspace: "Default",
      member_key: `chat-draft/${id}`,
      ...over,
    })
    const chatDrafts = [
      chatDraft("c-beta", "Beta"),
      chatDraft("c-alpha", "Alpha", { project: "z", edited_at: "2026-01-01T00:00:00Z" }),
      chatDraft("c-away", "Away", { workspace: "Work" }),
    ]
    const withChat = { ...input, drafts: undefined, chatDrafts }
    const rowsOf = (sort: string) => buildSidebar({ ...withChat, view: legacy(sort) }).rows

    it("builds a row for the active workspace only, never held", () => {
      const s = buildSidebar(withChat)
      expect(s.rows.find((r) => r.title === "Beta")).toMatchObject({
        kind: "chat-draft",
        key: "chat-draft/c-beta",
        href: "#/chat-drafts/c-beta",
        status: { words: "Draft", tone: "muted" },
        agents: [],
      })
      expect(s.rows.some((r) => r.title === "Away")).toBe(false)
      expect(s.held.some((r) => r.kind === "chat-draft")).toBe(false)
    })

    it("reads none when the snapshot has none", () => {
      expect(buildSidebar({ ...input, drafts: undefined }).rows.map((r) => r.title)).toEqual([
        "Blog",
        "Chat",
        "Mid",
      ])
    })

    it.each([
      ["name", ["Alpha", "Beta", "Blog", "Chat", "Mid"]],
      ["activity", ["Mid", "Beta", "Alpha", "Chat", "Blog"]],
      ["project", ["Beta", "Blog", "Chat", "Mid", "Alpha"]],
      ["status", ["Blog", "Chat", "Alpha", "Beta", "Mid"]],
    ])("sorts under %s", (sort, expected) => {
      expect(rowsOf(sort).map((r) => r.title)).toEqual(expected)
    })

    it("groups by project and by Draft, and numbers contiguously", () => {
      const groupOf = (sort: string) =>
        Object.fromEntries(
          rowsOf(sort)
            .filter((r) => r.kind === "chat-draft")
            .map((r) => [r.title, r.group]),
        )
      expect(groupOf("project")).toEqual({ Alpha: "z", Beta: "p" })
      expect(groupOf("status")).toEqual({ Alpha: "Draft", Beta: "Draft" })
      expect(rowsOf("name").map((r) => r.number)).toEqual([1, 2, 3, 4, 5])
    })
  })
})

describe("sort and group view", () => {
  const view = (over: Partial<WorkspaceView> = {}): WorkspaceView => ({
    needs_you_on_top: false,
    starred_on_top: false,
    group: "none",
    sort: "name",
    ...over,
  })
  const keys = (rs: { key: string }[]) => rs.map((r) => r.key)
  const build = (v: WorkspaceView, rows: EpicListRow[]) =>
    buildSidebar({ ...base, rows, sessions: [], placements: [], view: v })

  it("a workspace with nothing saved has Needs you on top, no Starred, no group, sort by name", () => {
    expect(viewOfWorkspace(undefined)).toEqual(view({ needs_you_on_top: true }))
    expect(viewOfWorkspace({})).toEqual(view({ needs_you_on_top: true }))
    const rows = [
      row("p:a", { name: "a" }),
      row("p:n", { name: "z", section: SectionNeedsYou }),
      row("p:s", { name: "m", starred: true }),
    ]
    expect(keys(buildSidebar({ ...base, rows, sessions: [], placements: [] }).rows)).toEqual([
      "p:n",
      "p:a",
      "p:s",
    ])
  })

  it("Needs you + Starred come first, then Needs you, then Starred, then the rest", () => {
    const rows = [
      row("p:a", { name: "a" }),
      row("p:s", { name: "b", starred: true }),
      row("p:n", { name: "c", section: SectionNeedsYou }),
      row("p:ns", { name: "z", section: SectionNeedsYou, starred: true }),
    ]
    const v = view({ needs_you_on_top: true, starred_on_top: true })
    expect(keys(build(v, rows).rows)).toEqual(["p:ns", "p:n", "p:s", "p:a"])
  })

  it("each switch works alone", () => {
    const rows = [
      row("p:a", { name: "a" }),
      row("p:s", { name: "b", starred: true }),
      row("p:n", { name: "z", section: SectionNeedsYou }),
    ]
    expect(keys(build(view({ starred_on_top: true }), rows).rows)).toEqual(["p:s", "p:a", "p:n"])
    expect(keys(build(view({ needs_you_on_top: true }), rows).rows)).toEqual(["p:n", "p:a", "p:s"])
    expect(keys(build(view(), rows).rows)).toEqual(["p:a", "p:s", "p:n"])
  })

  it("chats and drafts take part in the on-top rule", () => {
    const sessions = [session("c1", "p", { name: "Zed chat" }), session("c2", "p", { name: "Amy" })]
    const placements = [
      place("c1", "chat", { workspace: "Default", starred: true }),
      place("c2", "chat", { workspace: "Default" }),
    ]
    const s = buildSidebar({
      ...base,
      rows: [],
      sessions,
      placements,
      view: view({ starred_on_top: true }),
    })
    expect(keys(s.rows)).toEqual(["c1", "c2"])
  })

  it("on-top rows float to the top of their own group, with no separate block", () => {
    const rows = [
      row("p:a", { name: "a", project: "p" }),
      row("p:s", { name: "z", project: "p", starred: true }),
      row("q:a", { name: "b", project: "q" }),
      row("q:n", { name: "y", project: "q", section: SectionNeedsYou }),
      row("q:s", { name: "c", project: "q", starred: true }),
    ]
    const v = view({ needs_you_on_top: true, starred_on_top: true, group: "project" })
    const s = build(v, rows)
    expect(keys(s.rows)).toEqual(["p:s", "p:a", "q:n", "q:s", "q:a"])
    expect(s.rows.map((r) => r.group)).toEqual(["p", "p", "q", "q", "q"])
  })

  it("group by project sorts groups by project and rows by name, and hides the project on line 2", () => {
    const rows = [
      row("q:b", { name: "b", project: "q" }),
      row("p:z", { name: "z", project: "p" }),
      row("q:a", { name: "a", project: "q" }),
    ]
    const s = build(view({ group: "project" }), rows)
    expect(keys(s.rows)).toEqual(["p:z", "q:a", "q:b"])
    expect(s.rows.map((r) => r.group)).toEqual(["p", "q", "q"])
    expect(s.rows.every((r) => !r.line2.project && r.line2.status)).toBe(true)
  })

  it("group by status names the status, orders Needs you, working, then idle, and hides status on line 2", () => {
    const rows = [
      row("p:i", { name: "idle", status_words: "Done" }),
      row("p:n", { name: "needy", section: SectionNeedsYou }),
      row("p:w", { name: "busy", working: true }),
    ]
    const s = build(view({ group: "status" }), rows)
    expect(keys(s.rows)).toEqual(["p:n", "p:w", "p:i"])
    expect(s.rows.map((r) => r.group)).toEqual([NEEDS_YOU, "Working", "Done"])
    expect(s.rows.every((r) => r.line2.project && !r.line2.status)).toBe(true)
  })

  it("no grouping leaves group unset and line 2 whole", () => {
    const s = build(view(), [row("p:a", { name: "a" })])
    expect(s.rows[0].group).toBeUndefined()
    expect(s.rows[0].line2.project).toBe(true)
  })

  it("sorts by name, case-insensitively, or by last activity, newest first", () => {
    const rows = [
      row("p:b", { name: "beta", last_activity_at: "2026-01-01T00:00:00Z" }),
      row("p:a", { name: "Alpha", last_activity_at: "2026-03-01T00:00:00Z" }),
      row("p:n", { name: "none" }),
    ]
    expect(keys(build(view(), rows).rows)).toEqual(["p:a", "p:b", "p:n"])
    expect(keys(build(view({ sort: "activity" }), rows).rows)).toEqual(["p:a", "p:b", "p:n"])
    const rev = [
      row("p:x", { name: "x", last_activity_at: "2026-03-01T00:00:00Z" }),
      row("p:y", { name: "y", last_activity_at: "2026-04-01T00:00:00Z" }),
    ]
    expect(keys(build(view({ sort: "activity" }), rev).rows)).toEqual(["p:y", "p:x"])
  })

  it("sorts within on-top rows and within groups by the chosen sort", () => {
    const rows = [
      row("p:old", { name: "a", project: "p", last_activity_at: "2026-01-01T00:00:00Z" }),
      row("p:new", { name: "b", project: "p", last_activity_at: "2026-02-01T00:00:00Z" }),
    ]
    const v = view({ group: "project", sort: "activity" })
    expect(keys(build(v, rows).rows)).toEqual(["p:new", "p:old"])
  })

  describe("old saved values migrate", () => {
    it.each([
      ["needs-you", view({ needs_you_on_top: true })],
      ["name", view()],
      ["activity", view({ sort: "activity" })],
      ["project", view({ group: "project" })],
      ["status", view({ group: "status" })],
    ])("%s", (sort, want) => {
      expect(viewOfWorkspace({ sort })).toEqual(want)
    })

    it("an unknown old value or a part of a view reads as the default", () => {
      expect(viewOfWorkspace({ sort: "bogus" })).toEqual(viewOfWorkspace(undefined))
      expect(viewOfWorkspace({ view: { group: "bogus", sort: "bogus" } as never })).toEqual(
        view({ needs_you_on_top: true }),
      )
    })

    it("an old project sort still groups by project, with no on-top rows", () => {
      const rows = [
        row("q:a", { name: "a", project: "q" }),
        row("p:n", { name: "z", project: "p", section: SectionNeedsYou }),
        row("p:a", { name: "b", project: "p" }),
      ]
      const s = build(viewOfWorkspace({ sort: "project" }), rows)
      expect(keys(s.rows)).toEqual(["p:a", "p:n", "q:a"])
    })
  })
})
