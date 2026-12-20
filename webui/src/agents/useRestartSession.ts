import { useNavigate } from "react-router"
import { agentPath } from "../hrefs"
import type { SessionInfo, SessionResult } from "../generated/server"
import { postCreateSession, type CreateSession } from "./newSession"

/** Restart on the Agents page: a new session in the same dir with the same harness and name, then go to it. */
export function useRestartSession(create: CreateSession = postCreateSession) {
  const navigate = useNavigate()
  return async (s: SessionInfo): Promise<SessionResult> => {
    const res = await create({ project: s.project, dir: s.dir, harness: s.harness, name: s.name })
    if (!res.refused && res.session) navigate(agentPath(res.session.id))
    return res
  }
}
