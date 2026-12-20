import { Box, Spinner, Text } from "@chakra-ui/react"
import { PermissionKindPlan, PermissionKindPrompt, type SessionFailure } from "../generated/server"
import { Button } from "../ui/button/Button"
import { refusalText, useWrite } from "../useWrite"
import { BannerFrame, WHITE_PRIMARY } from "./BannerFrame"
import type { PostKeys } from "./keys"
import { usePermission, type FetchPermission } from "./permission"

type Answer = "Close dialog" | "Deny" | "Allow once"

const DECISIONS = { Deny: "deny", "Allow once": "allow" } as const

const CLOSE_HELP = "Close dialog sends Esc. Use Show screen to pick an option instead."
const ASKS_PERMISSION = "The session asks for permission."

/** Esc closes a dialog or cancels a question. A permission prompt has its own answers. */
const NOTICES = {
  dialog: {
    headline: "The session shows a dialog and waits for a key.",
    help: CLOSE_HELP,
    answers: ["Close dialog"],
  },
  question: {
    headline: "The session asks a question and waits for a key.",
    help: CLOSE_HELP,
    answers: ["Close dialog"],
  },
  permission: {
    headline: ASKS_PERMISSION,
    help: "Allow once answers yes this time only. Deny declines.",
    answers: ["Deny", "Allow once"],
  },
  plan: {
    headline: "The session asks you to approve a plan.",
    help: CLOSE_HELP,
    answers: ["Close dialog"],
  },
  // A prompt that is not read yet or cannot be read: nothing answers a dialog nobody has read.
  screenOnly: { headline: ASKS_PERMISSION, help: "", answers: [] },
} satisfies Record<string, { headline: string; help: string; answers: Answer[] }>

export type BlockedWhy = "dialog" | "question" | "permission"

/** A Blocked reason the page can answer or close. The others, such as an error, have nothing to send. */
export const isBlockedWhy = (why?: string): why is BlockedWhy =>
  why === "dialog" || why === "question" || why === "permission"

/** The server's refusal texts are generic; these say what to do instead. */
const PERMISSION_REFUSALS: Record<string, string> = {
  "not-approvable": "This request needs a real answer. Use the key bar in Show screen.",
  "not-delivered": "The answer did not reach the session. Check Show screen.",
  "request-changed": "The session asks for something else now. Read the new prompt, then answer.",
  "not-blocked": "The session is not waiting for permission any more.",
}

/** A Blocked session the person can unblock from the page. */
export function BlockedNotice({
  why,
  screenOnly,
  failure,
  sessionId,
  keys,
  readPermission,
  onScreen,
  agent = "The session",
}: {
  /** Who asks, as the screen-only line names it. */
  agent?: string
  why: BlockedWhy
  /** Offers Screen alone: no permission read and no answers. */
  screenOnly?: boolean
  failure: SessionFailure
  sessionId: string
  keys: PostKeys
  readPermission: FetchPermission
  onScreen: () => void
}) {
  const asksPermission = why === "permission" && !screenOnly
  const { permission, reread } = usePermission(sessionId, asksPermission, readPermission)
  const variant =
    why !== "permission"
      ? why
      : permission?.kind === PermissionKindPlan
        ? "plan"
        : permission?.kind === PermissionKindPrompt
          ? "permission"
          : "screenOnly"
  // The dialog on the screen is then the only place to answer, so the headline says enough.
  const { headline, help, answers } = screenOnly
    ? { headline: NOTICES[why].headline, help: "", answers: [] }
    : NOTICES[variant]
  // An answer changes no Design state, so it skips the refresh and shows its refusal inline.
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const problem = refusal ? refusalText(refusal) : error

  const close = () => keys({ id: sessionId, key: "esc", only_blocked: true })
  const decide = async (decision: "allow" | "deny") => {
    const res = await keys({
      id: sessionId,
      only_blocked: true,
      permission: decision,
      ...(permission?.request_id ? { request_id: permission.request_id } : {}),
    })
    if (res.refused && res.reason === "request-changed") reread()
    const message = res.refused ? PERMISSION_REFUSALS[res.reason ?? ""] : undefined
    return message ? { ...res, message } : res
  }
  const send = (answer: Answer) =>
    run(answer === "Close dialog" ? close : () => decide(DECISIONS[answer]))

  return (
    <BannerFrame
      kind={failure.kind}
      borderColor="tone.waiting.fg"
      // The mock puts a Blocked dialog's text and buttons in one row on a wide screen.
      flexDirection={{ base: "column", md: "row" }}
      alignItems={{ base: "stretch", md: "center" }}
      gap="3"
      // The mock's banner is 4px wider, which keeps the one-line body from wrapping at 370px.
      px="2.5"
    >
      <Box display="flex" flexDirection="column" gap="1" minW="0">
        {screenOnly && why === "permission" ? (
          <>
            <Text fontWeight="700">Blocked</Text>
            <Text fontSize="sm" color="text.muted" data-testid="blocked-notice-text">
              {agent} is asking for permission on its own screen.
            </Text>
          </>
        ) : (
          <Text fontWeight="600" data-testid="blocked-notice-text">
            <Text as="span" color="tone.waiting.fg">
              Blocked.
            </Text>{" "}
            {headline}
          </Text>
        )}
        {asksPermission && permission?.text && (
          <Text fontFamily="mono" fontSize="12.5px" color="text.muted" whiteSpace="pre-wrap">
            {permission.text}
          </Text>
        )}
        {failure.text && <Text fontSize="sm">{failure.text}</Text>}
        {help && (
          <Text fontSize="sm" color="text.muted">
            {help}
          </Text>
        )}
        {problem && (
          <Text role="alert" fontSize="sm" color="tone.deadlocked.fg">
            {problem}
          </Text>
        )}
      </Box>
      <Box
        display="flex"
        gap="2"
        flex="none"
        // The mock stretches several buttons to a 44px row on a phone; a lone Show screen keeps its own width.
        css={{
          "@media (max-width: 47.99em)": {
            "&:has(> button:nth-child(2)) > button": {
              flex: 1,
              height: "44px",
              justifyContent: "center",
            },
            "&:not(:has(> button:nth-child(2)))": { alignSelf: "flex-start" },
          },
        }}
      >
        <Button
          type="button"
          emphasis={screenOnly && why === "permission" ? "main" : "secondary"}
          {...(screenOnly && why === "permission" ? WHITE_PRIMARY : {})}
          onClick={onScreen}
        >
          Show screen
        </Button>
        {answers.map((name) => (
          <Button
            key={name}
            type="button"
            emphasis={name === "Deny" ? "secondary" : "main"}
            // The mock outlines Deny in the error colour; a secondary button ignores its tone.
            {...(name === "Deny"
              ? {
                  borderColor: "tone.deadlocked.fg",
                  css: { color: "{colors.tone.deadlocked.fg}" },
                }
              : {})}
            disabled={pending}
            onClick={() => send(name)}
          >
            {pending && <Spinner size="sm" />}
            {name}
          </Button>
        ))}
      </Box>
    </BannerFrame>
  )
}
