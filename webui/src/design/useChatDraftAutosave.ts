import { useEffect, useState } from "react"
import { useConnectionContext } from "../connection"
import type { ChatDraftPickResult } from "../generated/ops"
import { EventChatDraftsChanged, type ChatDraft } from "../generated/server"
import { useLatest } from "../hooks"
import { usePickHistory } from "../history/usePickHistory"
import { useRevisionAutosave } from "../useRevisionAutosave"
import type { ChatDraftsClient } from "./chatDrafts"

const SETTING_KEYS = [
  "project",
  "name",
  "harness",
  "model",
  "effort",
  "folder",
  "worktree",
  "dir",
] as const

/** The launch settings of a chat draft, saved with the brief in one revision. */
export type ChatSettings = Pick<ChatDraft, (typeof SETTING_KEYS)[number]>

const settingsOf = (d: ChatDraft): ChatSettings => ({
  project: d.project,
  name: d.name,
  harness: d.harness,
  model: d.model,
  effort: d.effort,
  folder: d.folder,
  worktree: d.worktree,
  dir: d.dir,
})

/** The facts that name the folder the next Start uses. */
const folderOf = ({ project, folder, dir }: ChatDraft) => ({ project, folder, dir })

export type StartFolder = ReturnType<typeof folderOf>

/** What the autosave holds. */
type ChatValue = { brief: string; settings: ChatSettings }

const chatValueOf = (d: ChatDraft): ChatValue => ({ brief: d.brief, settings: settingsOf(d) })

/** The settings of `value` that the server does not have yet. */
const changedSettings = (value: ChatValue, saved: ChatValue) =>
  Object.fromEntries(
    SETTING_KEYS.filter((k) => value.settings[k] !== saved.settings[k]).map((k) => [
      k,
      value.settings[k],
    ]),
  )

/**
 * The open chat draft's brief and settings and their autosave (`useRevisionAutosave`): it saves the
 * brief and the changed settings in one revision. `onGone` runs when the draft vanished (started or
 * removed elsewhere).
 */
export function useChatDraftAutosave({
  drafts,
  initial,
  onGone,
  onTheirs,
}: {
  drafts: ChatDraftsClient
  initial: ChatDraft
  onGone: (started?: string) => void
  onTheirs: (draft: ChatDraft) => void
}) {
  const [facts, setFacts] = useState(initial)
  // Held during a conflict, while `facts` keeps following the server.
  const [startFolder, setStartFolder] = useState(() => folderOf(initial))

  const autosave = useRevisionAutosave<ChatValue, ChatDraft>({
    initial: { value: chatValueOf(initial), revision: initial.revision },
    save: (value, saved, revision) =>
      drafts.save({
        id: initial.id,
        brief: value.brief,
        revision,
        ...changedSettings(value, saved),
      }),
    read: async () => {
      const res = await drafts.read(initial.id)
      return res.kind === "ok" ? { ...res, value: chatValueOf(res.draft) } : res
    },
    same: (a, b) => a.brief === b.brief && Object.keys(changedSettings(a, b)).length === 0,
    onGone,
    onTheirs,
    // The start folder moves with a draft this page saved or loaded.
    onAccept: (draft) => {
      setFacts(draft)
      setStartFolder(folderOf(draft))
    },
  })
  const { chain, phase, blocked, leaveGone } = autosave
  const { brief, settings } = autosave.value

  /** A success takes the returned brief, name and revision and keeps the page's other settings. */
  const pickHistory = usePickHistory<ChatDraft, ChatDraftPickResult>({
    timer: autosave.timer,
    chain,
    phase,
    revision: autosave.revision,
    onConflict: autosave.conflict,
    onGone: leaveGone,
    apply: (picked) =>
      // The saved settings include the name, so the next flush must not resend it.
      autosave.restore(
        (was) => ({ brief: picked.brief, settings: { ...was.settings, name: picked.name } }),
        picked,
      ),
  })

  // The sidebar row and the facts follow a change elsewhere; a gone draft sends the page away.
  const conn = useConnectionContext()
  // The client and connection are fixed for the page's life, so the effect below reads them through
  // a ref. `leaveGone` reads refs only, so a call from an old render is safe.
  const latestFns = useLatest({ conn, drafts, leaveGone, phase, blocked })
  useEffect(() => {
    const { phase, blocked } = latestFns.current
    const off = latestFns.current.conn.onEvent((_address, type) => {
      if (type !== EventChatDraftsChanged || phase.current === "finished") return
      latestFns.current.drafts
        .read(initial.id)
        .then((res) => {
          if (phase.current === "finished") return
          if (res.kind === "ok") {
            setFacts((was) => ({ ...res.draft, brief: was.brief }))
            // Until the person settles a conflict, the page keeps the folder it last saved.
            if (!blocked.current) setStartFolder(folderOf(res.draft))
          } else if (res.kind === "gone" && phase.current !== "held")
            latestFns.current.leaveGone(res.started)
        })
        .catch(() => {})
    })
    return () => {
      off()
    }
  }, [initial.id])

  const edit = (next: string) => autosave.edit((was) => ({ ...was, brief: next }))
  const editSettings = (patch: Partial<ChatSettings>) =>
    autosave.edit((was) => ({ ...was, settings: { ...was.settings, ...patch } }))

  /** Removes the draft: stops saving and deletes it once a save in flight is done. */
  const remove = () => {
    autosave.finish()
    chain.current = chain.current
      .then(async () => {
        await drafts.remove(initial.id)
      })
      .catch(() => {})
  }

  const [starting, setStarting] = useState(false)
  const [startError, setStartError] = useState(initial.start_error)

  /** Starts the chat: `onStarted` gets its session id. A failure keeps the draft and the page. */
  const start = async (onStarted: (session: string) => void) => {
    // Start carries the latest edit and sends no revision: a save of this page in flight would
    // otherwise make the server refuse it. The hold drops that save's late answer.
    const held = autosave.hold()
    if (!held) return
    const edit = held.dirty
      ? { brief: held.value.brief, ...changedSettings(held.value, held.saved) }
      : undefined
    setStarting(true)
    const endStart = () => {
      autosave.release()
      setStarting(false)
    }
    try {
      const res = await drafts.start(initial.id, edit)
      if (res.kind === "started") {
        autosave.finish()
        onStarted(res.session)
        return
      }
      if (res.kind === "gone") return leaveGone(res.started)
      setStartError(res.message)
      // The failed Start may have left a worktree; the draft says where.
      const again = await drafts.read(initial.id)
      if (again.kind === "ok") {
        autosave.rebase(chatValueOf(again.draft), again.draft.revision)
        setFacts((was) => ({ ...again.draft, brief: was.brief }))
        setStartFolder(folderOf(again.draft))
        // Words typed during Start save against the re-read revision.
        endStart()
        autosave.settle()
      } else if (again.kind === "gone") leaveGone(again.started)
    } catch (e) {
      setStartError(e instanceof Error ? e.message : "Start failed")
    } finally {
      endStart()
    }
  }

  return {
    facts,
    startFolder,
    brief,
    edit,
    settings,
    editSettings,
    status: autosave.status,
    banner: autosave.banner,
    bannerActions: autosave.bannerActions,
    pickHistory,
    remove,
    start,
    starting,
    startError,
  }
}
