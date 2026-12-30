import { useEffect, useRef, useState } from "react"
import type { SaveStatus } from "./design/SaveIndicator"
import { useLatest } from "./hooks"

const AUTOSAVE_MS = 800
const RETRY_MS = 5000

/**
 * `editing` saves; `held` is a caller's own request in flight, which saves nothing; `finished` is a
 * removed or gone document.
 */
type Phase = "editing" | "held" | "finished"

/** What a save or a read of the server's document answers. */
export type DocOutcome<D> =
  | { kind: "ok"; draft: D }
  | { kind: "deleted" }
  | { kind: "conflict" }
  | { kind: "gone"; started?: string }

/**
 * A value and its autosave against a revisioned server document: it saves 800 ms after an edit, a
 * stale revision raises the conflict banner, a failed save retries every 5 s, and leaving the page
 * flushes. A value is replaced on each edit, never mutated.
 */
export function useRevisionAutosave<V, D extends { revision: number }>({
  initial,
  save,
  read,
  same,
  onGone,
  onAccept,
  onTheirs,
  localCopy,
  takeEqual,
}: {
  /** `unsent` is a value the server does not have yet, shown in place of `value`. */
  initial: { value: V; revision: number; unsent?: V }
  /** `saved` is the server's value, for a caller that sends only what changed. */
  save: (value: V, saved: V, revision: number) => Promise<DocOutcome<D>>
  /** An "ok" answer carries the server document's `value`. */
  read: () => Promise<DocOutcome<D> & { value?: V }>
  same: (a: V, b: V) => boolean
  onGone?: (started?: string) => void
  /** A server document this page saved or loaded. */
  onAccept?: (doc: D) => void
  /** The page took the server's copy over its own, for state the value does not hold. */
  onTheirs?: (doc: D) => void
  /** For a caller that keeps unsent values outside the page. */
  localCopy?: {
    /** An edit, over the revision it will be saved from. */
    keep: (value: V, revision: number) => void
    /** The server holds `saved`; `value` is what the page has now. */
    held: (saved: V, value: V, revision: number) => void
  }
  /**
   * A refused save whose server value equals this page's takes that revision and raises no banner, as
   * after a save whose answer was lost.
   */
  takeEqual?: boolean
}) {
  const start = initial.unsent ?? initial.value
  const [value, setValue] = useState(start)
  const [status, setStatus] = useState<SaveStatus>("saved")
  const [banner, setBanner] = useState(false)

  const latest = useRef(start)
  // What the server last had, so an unchanged value saves nothing. Beside an `unsent` value it is
  // only `assumed`, until an answer replaces the whole object.
  const server = useRef<{ revision: number; value: V; assumed?: boolean }>({
    revision: initial.revision,
    value: initial.value,
    assumed: initial.unsent !== undefined,
  })
  // The value is another writer's, so the retry leaves it alone until an edit.
  const taken = useRef(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  // A count of holds, so a save sent before one can be told apart from one sent after.
  const holds = useRef(0)
  const chain = useRef<Promise<void>>(Promise.resolve())
  const phase = useRef<Phase>("editing")
  // The banner's ref twin, so a flush in flight sees it before a render.
  const blocked = useRef(false)
  // A banner action is running.
  const acting = useRef(false)
  // `flush` runs from timers and effects of old renders, so it reads the caller's functions here.
  const caller = useLatest({ save, read, same, onGone, onAccept, onTheirs, localCopy, takeEqual })

  const dirty = () => !caller.current.same(latest.current, server.current.value)

  const held = () =>
    caller.current.localCopy?.held(server.current.value, latest.current, server.current.revision)

  const finish = () => {
    phase.current = "finished"
    clearTimeout(timer.current)
  }

  const leaveGone = (started?: string) => {
    finish()
    caller.current.onGone?.(started)
  }

  const conflict = () => {
    blocked.current = true
    setBanner(true)
    setStatus("none")
  }

  /** Takes the server's revision when it already holds the page's value. */
  const agree = async () => {
    const theirs = await readServer()
    if (!theirs || !caller.current.same(theirs.value, latest.current)) return false
    server.current = { revision: theirs.doc.revision, value: theirs.value }
    held()
    caller.current.onAccept?.(theirs.doc)
    setStatus("saved")
    return true
  }

  const persist = async () => {
    // A save queued before the banner was raised must not send.
    if (phase.current !== "editing" || blocked.current) return
    if (!dirty()) {
      // Matching an assumed value proves nothing, and `held` may drop the only copy.
      if (!server.current.assumed) held()
      setStatus("saved")
      return
    }
    const sent = latest.current
    const gen = holds.current
    let res: DocOutcome<D>
    // A retry keeps the steady failure state until a save works.
    setStatus((was) => (was === "unsaved" ? was : "saving"))
    try {
      res = await caller.current.save(sent, server.current.value, server.current.revision)
    } catch {
      // "unsaved" is what starts the retry.
      if (gen === holds.current) setStatus(taken.current ? "none" : "unsaved")
      return
    }
    // A hold began after this save was sent; only the holder's answer counts now.
    if (phase.current !== "editing" || gen !== holds.current) return
    if (res.kind === "ok") {
      server.current = { revision: res.draft.revision, value: sent }
      held()
      caller.current.onAccept?.(res.draft)
      setStatus("saved")
    } else if (res.kind === "conflict") {
      if (caller.current.takeEqual && (await agree())) return
      // The read may have found the document gone, or a hold may have begun during it.
      if (phase.current === "editing" && gen === holds.current) conflict()
    } else if (res.kind === "gone") leaveGone(res.started)
  }

  const flush = () => {
    clearTimeout(timer.current)
    if (phase.current !== "editing" || blocked.current) return
    chain.current = chain.current.then(persist).catch(() => setStatus("unsaved"))
  }

  const edit = (change: (was: V) => V) => {
    taken.current = false
    latest.current = change(latest.current)
    setValue(latest.current)
    caller.current.localCopy?.keep(latest.current, server.current.revision)
    clearTimeout(timer.current)
    timer.current = setTimeout(flush, AUTOSAVE_MS)
  }

  /**
   * Shows a value that another writer has not saved yet. No timer sends it, but a flush does, from
   * `revision`.
   */
  const take = (next: V, revision: number) => {
    clearTimeout(timer.current)
    taken.current = true
    setStatus((was) => (was === "unsaved" ? "none" : was))
    latest.current = next
    if (!caller.current.same(next, server.current.value)) server.current.revision = revision
    setValue(next)
  }

  /**
   * Takes a server document over the page's value. `change` applies to the edited value and to the
   * server's apart, so the parts it leaves alone stay unsent edits.
   */
  const restore = (change: (was: V) => V, doc: D) => {
    server.current = { revision: doc.revision, value: change(server.current.value) }
    latest.current = change(latest.current)
    setValue(latest.current)
    held()
    caller.current.onAccept?.(doc)
    setStatus("restored")
  }

  /** The server's copy, or undefined when there is none to take. */
  const readServer = async () => {
    const res = await caller.current.read().catch(() => undefined)
    if (res?.kind === "ok") return { doc: res.draft, value: res.value as V }
    if (res?.kind === "gone") leaveGone(res.started)
  }

  const unblock = () => {
    blocked.current = false
    setBanner(false)
  }

  /** A banner button: it reads the server, and clicks while one runs are ignored. */
  const act = async (run: (theirs: { doc: D; value: V }) => void) => {
    if (acting.current) return
    acting.current = true
    try {
      const theirs = await readServer()
      if (theirs) run(theirs)
    } finally {
      acting.current = false
    }
  }

  const bannerActions = {
    keepMine: () =>
      act((theirs) => {
        server.current.revision = theirs.doc.revision
        unblock()
        flush()
      }),
    loadTheirs: () =>
      act((theirs) => {
        // Nothing is left to send, and a flush would turn "restored" into "saved".
        clearTimeout(timer.current)
        unblock()
        // The page's value is dropped on purpose, so no copy of it may stay behind.
        caller.current.localCopy?.held(latest.current, latest.current, server.current.revision)
        restore(() => theirs.value, theirs.doc)
        caller.current.onTheirs?.(theirs.doc)
      }),
    /** Saves what `merge` makes of both values over the server's. */
    saveMerged: (merge: (theirs: V, mine: V) => V) =>
      act((theirs) => {
        // The server's value too, so that only a result equal to it saves nothing.
        server.current = { revision: theirs.doc.revision, value: theirs.value }
        unblock()
        edit((mine) => merge(theirs.value, mine))
        flush()
      }),
  }

  /** Stops saving for a request that carries the edit itself; undefined while none may start. */
  const hold = () => {
    if (phase.current !== "editing" || blocked.current) return
    clearTimeout(timer.current)
    holds.current++
    phase.current = "held"
    return { value: latest.current, saved: server.current.value, dirty: dirty() }
  }

  /** Back to editing, unless the document was finished meanwhile. */
  const release = () => {
    if (phase.current === "held") phase.current = "editing"
  }

  /** Sets what the server has without touching the edited value. */
  const rebase = (next: V, revision: number) => {
    server.current = { revision, value: next }
  }

  /** Saves what was typed during a hold, if anything. */
  const settle = () => {
    if (dirty()) flush()
    else setStatus("saved")
  }

  const latestFlush = useLatest(flush)
  useEffect(() => {
    const leave = () => latestFlush.current()
    window.addEventListener("pagehide", leave)
    return () => {
      window.removeEventListener("pagehide", leave)
      leave()
    }
  }, [])

  useEffect(() => {
    if (status !== "unsaved") return
    const id = setInterval(() => latestFlush.current(), RETRY_MS)
    return () => clearInterval(id)
  }, [status])

  return {
    value,
    edit,
    take,
    status,
    banner,
    bannerActions,
    // For a caller with requests of its own that run beside the autosave.
    timer,
    chain,
    phase,
    blocked,
    revision: () => server.current.revision,
    taken: () => taken.current,
    dirty,
    conflict,
    restore,
    leaveGone,
    finish,
    hold,
    release,
    rebase,
    settle,
  }
}
