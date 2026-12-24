import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { useNavigate } from "react-router"
import { SetupDialog } from "../page/checks/SetupDialog"
import { postSaveChecks, type SaveChecks } from "../checks/setup"
import { fetchChecksStatus, type FetchChecksStatus, type ProjectChecks } from "../checks/status"
import { useConnectionContext } from "../connection"
import { writeStoredProjects } from "../epics/storedProjects"
import type { AddProjectResult } from "../generated/ops"
import type { ProjectInfo } from "../generated/server"
import { showToast } from "../ui/toaster"
import { AddProjectDialog } from "./AddProjectDialog"
import { fetchFolders, postAddProject, type FetchFolders, type PostAddProject } from "./addProject"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { fetchProjects, type FetchProjects } from "./projects"

const MarkButton = chakra("button")

function ProjectRow({
  project,
  checks,
  onOpen,
  onSetup,
}: {
  project: ProjectInfo
  checks?: ProjectChecks
  onOpen: () => void
  onSetup: () => void
}) {
  const [showError, setShowError] = useState(false)
  // A built-in project has no checks of its own to set up.
  const missing = !project.built_in && checks?.missing
  const error = !project.built_in ? checks?.error : undefined
  return (
    <Box borderBottomWidth="1px" borderColor="hairline" py="3" minWidth="0">
      <Box display="flex" flexWrap="wrap" alignItems="center" gap="2" minWidth="0">
        <chakra.button
          type="button"
          onClick={onOpen}
          display="flex"
          alignItems="center"
          gap="3"
          flex="1 1 12rem"
          minWidth="0"
          textAlign="left"
          cursor="pointer"
        >
          <Box minWidth="0" flex="1">
            <Text fontWeight="600" overflowWrap="anywhere">
              {project.name}
            </Text>
            {project.repo && (
              <Text fontSize="13px" color="text.muted" overflowWrap="anywhere">
                {project.repo}
              </Text>
            )}
          </Box>
          {project.built_in && (
            <Chip tone="muted" fontSize="12px">
              built-in
            </Chip>
          )}
        </chakra.button>
        {missing && (
          <MarkButton
            type="button"
            cursor="pointer"
            onClick={onSetup}
            aria-label={`checks missing for ${project.name}`}
          >
            <Chip tone="waiting" fontSize="12px">
              checks missing
            </Chip>
          </MarkButton>
        )}
        {error && (
          <MarkButton
            type="button"
            cursor="pointer"
            aria-expanded={showError}
            onClick={() => setShowError((v) => !v)}
          >
            <Chip tone="deadlocked" fontSize="12px">
              checks error
            </Chip>
          </MarkButton>
        )}
      </Box>
      {error && showError && (
        <Text mt="2" fontSize="13px" color="text.muted" overflowWrap="anywhere">
          {error}
        </Text>
      )}
    </Box>
  )
}

export function ProjectsPage({
  fetchList = fetchProjects,
  fetchChecks = fetchChecksStatus,
  saveChecks = postSaveChecks,
  fetchFolderList = fetchFolders,
  postAdd = postAddProject,
}: {
  fetchFolderList?: FetchFolders
  postAdd?: PostAddProject
  fetchList?: FetchProjects
  fetchChecks?: FetchChecksStatus
  saveChecks?: SaveChecks
}) {
  const conn = useConnectionContext()
  const navigate = useNavigate()
  const { data, failed, source, retry } = useFetched("projects", fetchList, conn)
  // Shares the "checks" cache key with the Epics page. A failed read only costs the marks.
  const {
    data: checks,
    failed: checksFailed,
    retry: rereadChecks,
  } = useFetched("checks", fetchChecks, conn)
  const [settingUp, setSettingUp] = useState<string>()
  const [adding, setAdding] = useState(false)
  // The project just added, until the fresh checks status says whether to open its setup.
  const [justAdded, setJustAdded] = useState<string>()
  useFetchedReady({ failed, source }, false)

  useEffect(() => {
    if (!justAdded) return
    if (checks?.projects.find((p) => p.project === justAdded)?.missing) setSettingUp(justAdded)
    setJustAdded(undefined)
  }, [justAdded, checks])

  const added = async (res: AddProjectResult) => {
    setAdding(false)
    if (res.existing) {
      showToast({ type: "success", title: `already added as ${res.name}` })
    }
    await Promise.all([retry(), rereadChecks()])
    if (res.name) setJustAdded(res.name)
  }

  const open = (name: string) => {
    writeStoredProjects([name])
    navigate("/epics")
  }
  const setupProject = checks?.projects.find((p) => p.project === settingUp)

  return (
    <DetailPage title={{ kind: "Projects" }}>
      <PageHeader
        title="Projects"
        icon={<PageIcon kind="epics" />}
        actions={
          <Button emphasis="main" onClick={() => setAdding(true)}>
            Add project
          </Button>
        }
      />
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the projects</Text>
          <Button emphasis="ghost" onClick={() => void Promise.all([retry(), rereadChecks()])}>
            Retry
          </Button>
        </Box>
      ) : !data ? (
        <FullScreenLoader label="Loading projects" />
      ) : (
        <Box mt="4" minWidth="0">
          {checksFailed && (
            <Box display="flex" flexWrap="wrap" alignItems="center" gap="3" mb="2">
              <Text color="text.muted">Could not load check status</Text>
              <Button emphasis="ghost" onClick={() => void Promise.all([retry(), rereadChecks()])}>
                Retry
              </Button>
            </Box>
          )}
          {data.map((p) => (
            <ProjectRow
              key={p.name}
              project={p}
              checks={checks?.projects.find((c) => c.project === p.name)}
              onOpen={() => open(p.name)}
              onSetup={() => setSettingUp(p.name)}
            />
          ))}
        </Box>
      )}
      {adding && (
        <AddProjectDialog
          fetchFolders={fetchFolderList}
          addProject={postAdd}
          onAdded={added}
          onClose={() => setAdding(false)}
        />
      )}
      {setupProject && (
        <SetupDialog
          project={setupProject}
          save={saveChecks}
          onSaved={rereadChecks}
          onClose={() => setSettingUp(undefined)}
        />
      )}
    </DetailPage>
  )
}
