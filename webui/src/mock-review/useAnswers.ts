import { useRef, useState } from "react"
import {
  MarkChoiceKeep,
  MarkChoiceUndo,
  type AnswerRequest,
  type Choice,
  type Group,
  type MarkChoice,
  type Repair,
  type Review,
  type Saved,
} from "../generated/mockreview"
import type { SaveMockAnswer, SaveMockMark } from "./fetch"

/** What the Person sees picked in one group, saved or not. */
export interface Draft {
  each: boolean
  /** One per screen of the group. */
  choices: (Choice | undefined)[]
  note: string
  /** The screen a pick is about while `each` is on. */
  screen: number
}

/** Orders the starts of reads against the ends of saves. */
let tick = 0
const startedAt = new WeakMap<Review, number>()

/**
 * A read that remembers when it started. A review not read this way, as a cached one, counts as
 * older than every save.
 */
export async function stampedRead(read: () => Promise<Review>) {
  const at = ++tick
  // A copy, so that reads never share a stamp.
  const review = { ...(await read()) }
  startedAt.set(review, at)
  return review
}

/** What the server holds for the group. */
export function draftOf(g: Group): Draft {
  const answers = g.screens.map((s) => g.answer ?? s.answer)
  return {
    each: g.each,
    choices: answers.map((a) => a?.choice),
    note: answers.find((a) => a)?.note ?? "",
    screen: Math.max(
      0,
      g.screens.findIndex((s) => s.mock),
    ),
  }
}

export const isMixed = (d: Draft) => new Set(d.choices).size > 1

/** A part the mock cannot show has no difference to go by, so a fix of it needs words. */
export const needsNote = (g: Group, d: Draft) =>
  d.choices.some((c, i) => c === "fix" && g.screens[i].unshown?.length)

interface Job {
  key: string
  /** What a failure shows on: a group, or a repair. */
  on: string
  save: () => Promise<Saved>
}

const markOf = (r: Repair) => `mark/${r.id}`

export function useAnswers(
  review: Review | null,
  address: string,
  saveAnswer: SaveMockAnswer,
  saveMark: SaveMockMark,
) {
  const [drafts, setDrafts] = useState<Record<string, Draft>>({})
  const [marks, setMarks] = useState<Record<string, boolean>>({})
  // The screen looked at is not an answer, so no read replaces it.
  const [screens, setScreens] = useState<Record<string, number>>({})
  const [failed, setFailed] = useState<Job[]>([])
  const [saved, setSaved] = useState<{ of: Review | null; reply: Saved } | null>(null)
  const [saving, setSaving] = useState(false)
  const queue = useRef<Job[]>([])
  const busy = useRef(false)
  const inFlight = useRef<Job | null>(null)
  const savedAt = useRef<Record<string, number>>({})
  const latest = useRef(review)
  latest.current = review

  // One save at a time, so an older one never lands after a newer one.
  async function pump() {
    if (busy.current) return
    busy.current = true
    setSaving(true)
    for (let job = queue.current.shift(); job; job = queue.current.shift()) {
      inFlight.current = job
      try {
        const reply = await job.save()
        savedAt.current[job.on] = ++tick
        setSaved({ of: latest.current, reply })
      } catch {
        const lost = job
        setFailed((f) => [...f.filter((j) => j.key !== lost.key), lost])
      }
    }
    inFlight.current = null
    busy.current = false
    setSaving(false)
  }

  function enqueue(job: Job, replaced = (j: Job) => j.key === job.key) {
    setFailed((f) => f.filter((j) => !replaced(j)))
    // Typing a note queues one save, not one per letter.
    if (queue.current.at(-1)?.key === job.key) queue.current.pop()
    queue.current.push(job)
    void pump()
  }

  function send(group: Group, target: string, req: Partial<AnswerRequest>) {
    const key = `${group.id}/${target}`
    const full = { address, group: group.id, ...req }
    // A whole-group pick replaces every earlier save of the group.
    enqueue(
      { key, on: group.id, save: () => saveAnswer(full) },
      (j) => j.key === key || (target === "all" && j.on === group.id),
    )
  }

  const failedOn = (on: string) => failed.some((j) => j.on === on)

  /** True when the review on screen holds every save of this tab on `on`. */
  function caughtUp(on: string) {
    const pending =
      inFlight.current?.on === on || queue.current.some((j) => j.on === on) || failedOn(on)
    const read = (review && startedAt.get(review)) ?? 0
    return !pending && read > (savedAt.current[on] ?? Infinity)
  }

  function draft(g: Group): Draft {
    const held = draftOf(g)
    let d = drafts[g.id] ?? held
    if (caughtUp(g.id)) {
      // The server stores no note without a choice, so only this tab has the typed one.
      d = held.choices.some(Boolean) ? held : { ...held, note: d.note }
    }
    return { ...d, screen: screens[g.id] ?? held.screen }
  }
  const set = (g: Group, d: Draft) => setDrafts((all) => ({ ...all, [g.id]: d }))

  function sendScreen(g: Group, d: Draft, i: number) {
    const { file, state, width } = g.screens[i]
    send(g, `screen${i}`, { screen: { file, state, width }, choice: d.choices[i], note: d.note })
  }

  function retryOn(on: string) {
    const again = failed.filter((j) => j.on === on)
    setFailed((f) => f.filter((j) => j.on !== on))
    queue.current.push(...again)
    void pump()
  }

  const undone = (r: Repair) => (caughtUp(markOf(r)) ? r.undone : (marks[r.id] ?? r.undone))

  /** The server's count, less the groups in it that have a failed save. */
  function answeredCount() {
    if (!review) return 0
    // A finished review takes no save, so a failed one changes nothing.
    const open = review.state !== "finished"
    const reply = saved && saved.of === review ? saved.reply : null
    const counted =
      reply?.answered_groups ?? review.groups.filter((g) => g.answered).map((g) => g.id)
    const lost = open ? counted.filter(failedOn).length : 0
    return (reply ?? review).answered - lost
  }

  return {
    answered: answeredCount(),
    draft,
    // A finish now would miss a pick the server does not have yet.
    unsaved: saving || failed.length > 0,
    failed: (g: Group) => failedOn(g.id),
    undone,
    markFailed: (r: Repair) => failedOn(markOf(r)),
    retryMark: (r: Repair) => retryOn(markOf(r)),
    mark(r: Repair, undone: boolean) {
      setMarks((all) => ({ ...all, [r.id]: undone }))
      const choice: MarkChoice = undone ? MarkChoiceUndo : MarkChoiceKeep
      const req = { address, repair: r.id, choice }
      enqueue({ key: markOf(r), on: markOf(r), save: () => saveMark(req) })
    },
    pick(g: Group, choice: Choice) {
      const d = draft(g)
      const choices = d.choices.map((c, i) => (!d.each || i === d.screen ? choice : c))
      const next = { ...d, choices }
      set(g, next)
      if (d.each) sendScreen(g, next, d.screen)
      else send(g, "all", { choice, note: d.note })
    },
    setNote(g: Group, note: string) {
      const next = { ...draft(g), note }
      set(g, next)
      if (!next.each) return send(g, "all", { choice: next.choices[0], note })
      const i = next.choices[next.screen] ? next.screen : next.choices.findIndex((c) => c)
      sendScreen(g, next, i)
    },
    showScreen: (g: Group, screen: number) => setScreens((all) => ({ ...all, [g.id]: screen })),
    toggleEach(g: Group) {
      const d = draft(g)
      const each = !d.each
      const choices = !each && isMixed(d) ? d.choices.map(() => undefined) : d.choices
      set(g, { ...d, each, choices })
      send(g, "each", { each })
    },
    retry: (g: Group) => retryOn(g.id),
  }
}

export type Answers = ReturnType<typeof useAnswers>
