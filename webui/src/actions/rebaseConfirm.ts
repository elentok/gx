import {
  postEpicRebasePreview,
  postEpicRebasePushPreview,
  type RebasePreviewResult,
  type RebasePushPreviewResult,
} from "../epics/queue"
import type { Entity } from "./entity"
import type { ConfirmContent } from "./registry"

/** Read at confirm time, never from the epic's cached data: origin may have changed. */
export const prepareRebase = (e: Entity) => postEpicRebasePreview({ address: e.key, state: "" })

const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

export const preparePushAgain = (e: Entity) =>
  postEpicRebasePushPreview({ address: e.key, state: "" })

export function pushAgainBody(e: Entity, prepared: RebasePushPreviewResult): ConfirmContent {
  const commits = (prepared.refused ? undefined : prepared.remote_commits) ?? []
  const one = commits.length === 1
  return {
    lines: [
      `Someone pushed ${count(commits.length, "commit")} to ${e.name} after your last push. ${one ? "It is" : "They are"} not on your local branch.`,
    ],
    warnings: [
      `gx force-pushes ${e.name} with --force-with-lease and overwrites ${one ? "this commit" : "these commits"}. Bring ${one ? "it" : "them"} into the branch yourself first if you want to keep ${one ? "it" : "them"}.`,
    ],
    rows: commits,
  }
}

/** `prepared` is an accepted preview; a refused one closes the confirm before this runs. */
export function rebaseBody(e: Entity, prepared: RebasePreviewResult): ConfirmContent {
  const preview = prepared.refused ? {} : prepared.rebase_preview
  const tickets = preview.tickets ?? []
  const agents = preview.agents ?? []
  const running = tickets.filter((t) => t.running).length + agents.length
  const branches = `the feature branch and ${count(tickets.length, "ticket branch", "ticket branches")} on main`
  const pr = preview.pr_url ? `, which updates the PR ${preview.pr_url}` : ""
  return {
    lines: [
      running
        ? `gx stops ${count(running, "agent")} and saves ${running === 1 ? "its" : "their"} unfinished edits. It rebases ${branches}, then the epic runs again by itself.`
        : `No agents are running. gx rebases ${branches}.`,
    ],
    warnings: preview.remote_branch
      ? [`gx force-pushes origin/${e.key.split(":").pop()} with --force-with-lease${pr}.`]
      : [],
    rows: running
      ? [...tickets, ...agents.map((a) => ({ ...a, running: true }))].map(
          (t) => `${t.id} ${t.title}${t.running ? " (running)" : ""}`,
        )
      : undefined,
  }
}
