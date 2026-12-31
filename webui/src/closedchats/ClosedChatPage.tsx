import { Box, chakra, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { useLocation, useNavigate, useParams } from "react-router"
import { postResumeSession, type ResumeSession } from "../design/open"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { SessionResult } from "../generated/server"
import { agentPath } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { ChatMessages } from "../page/design/ChatCore"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { isTextTarget } from "../shell/keys"
import { inScratchpad } from "../scratchpad/mark"
import { useShell } from "../shell/ShellContext"
import { Button } from "../ui/button/Button"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { hasLayer } from "../ui/modal/layers"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { refusalText, useWrite } from "../useWrite"
import { ago, fetchClosedChat, harnessName } from "./closedchats"
import { FolderDialog, type FolderChoice } from "./FolderDialog"

export function ClosedChatPage({ resume = postResumeSession }: { resume?: ResumeSession }) {
  const id = useParams().chat ?? ""
  // Keyed so that one chat's Restore error never shows on another.
  return <ClosedChat key={id} id={id} resume={resume} />
}

function ClosedChat({ id, resume }: { id: string; resume: ResumeSession }) {
  const { search } = useLocation()
  const navigate = useNavigate()
  const shell = useShell()
  const fetched = useFetched("closed-chat", () => fetchClosedChat(id), undefined, { id })
  useFetchedReady(fetched)
  const restore = useWrite<SessionResult>({ toastRefusal: false, toastError: false })
  const restoreButton = useRef<HTMLButtonElement>(null)
  /** Set while the folder dialog is open: the chat's folder that is gone. */
  const [goneDir, setGoneDir] = useState<string>()
  const { data } = fetched
  const gone = data?.chat.project_gone
  const goneWhy = data?.chat.project
    ? `Cannot restore: the project “${data.chat.project}” is no longer in gx.`
    : "Cannot restore: this chat belongs to no project in gx."
  const why = gone
    ? goneWhy
    : // A gone folder is not a failure to report: the dialog asks for a new one.
      (restore.error ??
      (restore.refusal && !restore.refusal.gone_dir && refusalText(restore.refusal)))
  const resumeIn = (folder?: FolderChoice) => resume({ id, workspace: shell?.workspace, ...folder })
  const open = (res: SessionResult) => res.session && navigate(agentPath(res.session.id))
  const onRestore = () =>
    restore.run(
      async () => {
        const res = await resumeIn()
        // Set here: a refused write never reaches onDone.
        setGoneDir(res.gone_dir)
        return res
      },
      { onDone: open },
    )
  const back = () => navigate({ pathname: "/closed-chats", search })

  useEffect(() => {
    // Capture phase: an image viewer's layer is still up when the Escape that closes it arrives.
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || hasLayer() || isTextTarget(e.target) || inScratchpad(e.target))
        return
      // An open file hover card takes this Escape. It is not a layer: that would mute the app keys.
      if (document.querySelector('[data-file-hover-card][data-state="open"]')) return
      // The sidebar owns its own Escape.
      if (e.target instanceof Element && e.target.closest("aside")) return
      back()
    }
    window.addEventListener("keydown", onKey, true)
    return () => window.removeEventListener("keydown", onKey, true)
  })

  return (
    <DetailPage fill title={{ kind: "Closed chats" }}>
      <chakra.button
        type="button"
        data-mock-part="back"
        mt="3"
        alignSelf="flex-start"
        fontSize="sm"
        color="text.muted"
        cursor="pointer"
        onClick={back}
      >
        ← Closed chats
      </chakra.button>
      {/* Always drawn: it holds the phone's sidebar toggle while loading and after a failure. */}
      <PageHeader
        title={data?.chat.title ?? "Closed chat"}
        icon={<PageIcon kind="agent" />}
        subtitle={
          data &&
          [
            data.chat.project,
            harnessName(data.chat),
            `${data.chat.state} ${ago(data.chat.closed_at)}`,
          ]
            .filter(Boolean)
            .join(" · ")
        }
        actions={
          data && (
            <Button
              ref={restoreButton}
              data-mock-part="restore"
              size="sm"
              tone="running"
              disabled={gone || restore.pending}
              onClick={() => void onRestore()}
            >
              {restore.pending && <Spinner size="sm" />}
              Restore
            </Button>
          )
        }
        separator
        wrapSubtitle
      />
      {why && (
        <Text data-mock-part="refusal" role="alert" mt="2" fontSize="sm" color="tone.deadlocked.fg">
          {why}
        </Text>
      )}
      {fetched.failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the chat</Text>
          <Button emphasis="ghost" onClick={fetched.retry}>
            Retry
          </Button>
        </Box>
      ) : !data ? (
        <FullScreenLoader label="Loading the chat" />
      ) : (
        <Box data-mock-part="transcript" flex="1" minH="0" display="flex" flexDirection="column">
          <FileLinkProvider base={{ dir: data.chat.dir }}>
            <ChatMessages chat={data.transcript} sessionId={id} topAnchor />
          </FileLinkProvider>
        </Box>
      )}
      {data && goneDir && (
        <FolderDialog
          title={data.chat.title}
          dir={goneDir}
          project={data.chat.project}
          restore={resumeIn}
          onRestored={open}
          onClose={() => setGoneDir(undefined)}
          opener={restoreButton}
        />
      )}
    </DetailPage>
  )
}
