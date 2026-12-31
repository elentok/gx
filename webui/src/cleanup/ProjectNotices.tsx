import { Box, Spinner, Text } from "@chakra-ui/react"
import type { CleanupProject } from "../generated/server"
import { Notice } from "./Notice"

const joinNames = (names: string[]) =>
  names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`

/** Says which projects' items are not on the page, as the server read reports them. */
export function ProjectNotices({
  projects,
  chosen,
}: {
  projects: CleanupProject[]
  /** The filter shows one project, so there are no others on the page. */
  chosen: boolean
}) {
  const scanning = projects.filter((p) => p.state === "scanning").map((p) => p.project)
  return (
    <>
      {scanning.length > 0 && (
        <Notice tone="muted">
          <Box display="flex" alignItems="center" gap="3">
            <Spinner size="sm" />
            <Text>
              {`Still scanning ${joinNames(scanning)}.${chosen ? "" : " Showing the other projects."}`}
            </Text>
          </Box>
        </Notice>
      )}
      {projects
        .filter((p) => p.state === "failed")
        .map((p) => (
          <Notice key={p.project} tone="deadlocked">
            {`${p.project} could not be scanned: ${p.error}. Its items are not listed. The other projects are complete.`}
          </Notice>
        ))}
    </>
  )
}
