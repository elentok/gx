import { apiFetch } from "../apiFetch"
import type { ProjectInfo } from "../generated/server"

export type FetchProjects = () => Promise<ProjectInfo[]>

export const fetchProjects: FetchProjects = async () => {
  const res = await apiFetch("/v1/projects")
  if (!res.ok) throw new Error(`projects: HTTP ${res.status}`)
  return res.json()
}
