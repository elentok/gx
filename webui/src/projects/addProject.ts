import { apiFetch } from "../apiFetch"
import { readWrite } from "../design/open"
import type { AddProjectRequest, AddProjectResult, FolderCompletion } from "../generated/ops"

export type FetchFolders = (path: string) => Promise<FolderCompletion>
export type PostAddProject = (body: AddProjectRequest) => Promise<AddProjectResult>

export const fetchFolders: FetchFolders = async (path) => {
  const res = await apiFetch(`/v1/projects/folders?${new URLSearchParams({ path })}`)
  if (!res.ok) throw new Error(`folders: HTTP ${res.status}`)
  return res.json()
}

export const postAddProject: PostAddProject = async (body) => {
  const res = await apiFetch("/v1/projects/add", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  return readWrite(res)
}
