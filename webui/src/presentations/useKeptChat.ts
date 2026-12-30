import { useEffect, useState } from "react"
import type { Presentation } from "../generated/presentationlist"
import type { SessionInfo } from "../generated/server"

/**
 * The chat of the server's first answer that names one, kept until the page is opened again. A kept chat
 * that was removed gives way to the server's answer, which is asked for again. An answer that arrives
 * while the draft has text is passed over for good, so clearing the box does not swap the draft away.
 */
export function useKeptChat(
  address: string,
  answered: string,
  /** The live session list; a cached one may predate the chat, so it cannot say the chat is gone. */
  live: SessionInfo[] | null | undefined,
  refetch: () => void,
  answer: Presentation | null,
  draftTyped: boolean,
): { chatId: string; gone: boolean; started: (chatId: string) => void; drop: () => void } {
  // `awaited`: a chat this page just started, which the session list may not have yet.
  // `left`: chats the person left for a new one, which a later answer must not bring back.
  const [kept, setKept] = useState<{
    address: string
    chat: string
    awaited: boolean
    passed?: Presentation | null
    left?: string[]
    // The `updated_at`, not the answer object: each refetch gives a new one.
    skipped?: { chat: string; version?: string }
  }>({ address, chat: answered, awaited: false })
  const chatId = kept.address === address ? kept.chat : answered
  const awaited = kept.address === address && kept.awaited
  const listed = !!live?.some((s) => s.id === chatId)
  const gone = !!chatId && !!live && !listed && !awaited
  const skipped = kept.skipped?.chat === answered && kept.skipped.version === answer?.updated_at
  const offered =
    (!kept.chat || gone) && answered !== kept.chat && !kept.left?.includes(answered) && !skipped
  if (kept.address !== address) setKept({ address, chat: answered, awaited: false })
  else if (offered && draftTyped) {
    if (kept.passed !== answer) setKept({ ...kept, passed: answer })
  } else if (offered && kept.passed !== answer) setKept({ ...kept, chat: answered, awaited: false })
  else if (awaited && listed) setKept({ ...kept, awaited: false })
  useEffect(() => {
    if (gone) refetch()
  }, [gone, refetch])
  const started = (chat: string) => setKept({ ...kept, chat, awaited: true })
  // A newer chat passed over earlier is skipped too: the person asked for a new one. Only that version
  // of it, so its next save brings it. The same id as the left chat stays out through `left`.
  const drop = () =>
    setKept({
      address,
      chat: "",
      awaited: false,
      left: [...(kept.left ?? []), chatId],
      skipped: { chat: answered, version: answer?.updated_at },
    })
  return { chatId, gone, started, drop }
}
