import { useEffect, useRef, useState } from "react"
import { RESYNC_EVENT, useConnectionContext } from "../connection"
import type { Scratchpad } from "../generated/ops"
import { EventScratchpadChanged } from "../generated/server"
import { useLatest } from "../hooks"
import { readPageCache, writePageCache } from "../pageCache"
import { useRevisionAutosave } from "../useRevisionAutosave"
import type { ScratchpadClient } from "./client"
import { COPY_KEY, parseCopy, readCopy, settleCopy, writeCopy } from "./localCopy"

const READ_RETRY_MS = 5000

const CACHE_KEY = "scratchpad"

/** The server's text first, one blank line, this side's text. An empty side adds nothing. */
const joinBoth = (theirs: string, mine: string) =>
  theirs && mine ? `${theirs.replace(/\n+$/, "")}\n\n${mine.replace(/^\n+/, "")}` : theirs || mine

/**
 * The note and its autosave. It reads the note when the window first opens, or at once when there is
 * unsaved text from before. Until then, or until the answer, it holds that text or the copy this tab
 * saw last, if any. Mount it outside the window, so that a save that failed keeps retrying while the
 * window is closed. Once it has read the note, it reads again on a change from elsewhere.
 * `replacing` runs just before text from such a read, or from another tab, replaces the shown text.
 */
export function useScratchpadAutosave(
  client: ScratchpadClient,
  open: boolean,
  replacing: (next: string) => void,
) {
  const conn = useConnectionContext()
  const [cached] = useState(() => readPageCache<Scratchpad>(CACHE_KEY))
  const [copy] = useState(readCopy)
  const [read, setRead] = useState(false)
  // The stored copy still waits to be compared with the server.
  const restoring = useRef(copy !== null)
  // The person typed here, so another tab's text must not replace this one while it is unsaved.
  const typed = useRef(false)
  const autosave = useRevisionAutosave<string, Scratchpad>({
    initial: {
      value: cached?.text ?? "",
      revision: copy?.revision ?? cached?.revision ?? 0,
      unsent: copy?.text,
    },
    save: (text, _saved, revision) => client.save({ text, revision }),
    read: async () => {
      const res = await client.read()
      return res.kind === "ok" ? { ...res, value: res.draft.text } : res
    },
    same: Object.is,
    onAccept: (pad) => {
      restoring.current = false
      writePageCache(CACHE_KEY, pad)
    },
    localCopy: { keep: writeCopy, held: settleCopy },
    takeEqual: true,
  })
  /** Text the person did not type replaces the shown text through here, except on the first load. */
  const replace = (next: string, apply: () => void) => {
    replacing(next)
    apply()
  }
  const latest = useLatest({ client, autosave, conn, replace })
  // Before the first read starts there is nothing to bring up to date.
  const started = useRef(false)

  useEffect(() => {
    const reread = async () => {
      const res = await latest.current.client.read()
      const note = latest.current.autosave
      // Checked after the answer, so typing during the read is kept. Unsaved text keeps its base
      // revision, so that the next save finds the clash. A clash waits for the person.
      if (res.kind !== "ok" || restoring.current || note.blocked.current || note.dirty()) return
      if (res.draft.revision <= note.revision()) return
      latest.current.replace(res.draft.text, () => note.restore(() => res.draft.text, res.draft))
    }
    const off = latest.current.conn.onEvent((_address, type) => {
      if (type !== EventScratchpadChanged && type !== RESYNC_EVENT) return
      if (!started.current) return
      // On the save chain, so a tab never takes its own save in flight for a change from elsewhere.
      const { chain } = latest.current.autosave
      chain.current = chain.current.then(reread).catch(() => {})
    })
    return () => {
      off()
    }
  }, [])

  useEffect(() => {
    if ((!open && !restoring.current) || read) return
    started.current = true
    let live = true
    let retry: ReturnType<typeof setTimeout>
    const load = () => {
      const again = () => {
        if (live) retry = setTimeout(load, READ_RETRY_MS)
      }
      latest.current.client.read().then((res) => {
        if (!live) return
        if (res.kind !== "ok") return again()
        const note = latest.current.autosave
        const server = res.draft
        if (restoring.current) {
          restoring.current = false
          if (server.text === note.value) note.restore(() => server.text, server)
          else {
            const unchanged = server.revision === note.revision()
            note.rebase(server.text, note.revision())
            if (!unchanged) note.conflict()
            // This answer may come from a retry, which never sends another tab's text.
            else if (!note.taken()) note.settle()
          }
        } else if (!note.dirty() && server.revision >= note.revision()) {
          // Typing over the cached copy wins, as does a save that overtook this read.
          note.restore(() => server.text, server)
        }
        setRead(true)
      }, again)
    }
    load()
    return () => {
      live = false
      clearTimeout(retry)
    }
  }, [open, read])

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key !== COPY_KEY) return
      const note = latest.current.autosave
      const mine = () => {
        const now = latest.current.autosave
        return now.blocked.current || (typed.current && now.dirty())
      }
      if (mine()) return
      const theirs = parseCopy(e.newValue)
      if (theirs) {
        typed.current = false
        latest.current.replace(theirs.text, () => note.take(theirs.text, theirs.revision))
      } else if (note.dirty()) {
        // The other tab's save put the server ahead of the text shown here.
        latest.current.client.read().then(
          (res) => {
            const now = latest.current.autosave
            if (res.kind === "ok" && !mine() && res.draft.revision >= now.revision())
              latest.current.replace(res.draft.text, () =>
                now.restore(() => res.draft.text, res.draft),
              )
          },
          () => {},
        )
      }
    }
    window.addEventListener("storage", onStorage)
    return () => window.removeEventListener("storage", onStorage)
  }, [])

  // Closing saves at once, however the window was closed.
  useEffect(() => {
    if (open) return () => latest.current.autosave.settle()
  }, [open])

  const edit = (change: (was: string) => string) => {
    typed.current = true
    autosave.edit(change)
  }

  const loaded = read || cached !== null || copy !== null
  const { loadTheirs, saveMerged } = autosave.bannerActions
  const clash = autosave.banner && {
    // Not the hook's keepMine: text typed back to what this tab last loaded must still be sent.
    keepMine: () => saveMerged((_theirs, mine) => mine),
    loadTheirs,
    keepBoth: () => saveMerged(joinBoth),
  }
  return { loaded, text: autosave.value, edit, status: autosave.status, clash }
}
