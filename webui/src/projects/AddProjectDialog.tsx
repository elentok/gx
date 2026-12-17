import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import type { AddProjectResult, FolderEntry } from "../generated/ops"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { TextBox } from "../ui/text-box/TextBox"
import { refusalText, useWrite } from "../useWrite"
import type { FetchFolders, PostAddProject } from "./addProject"

/** Asks for a folder and a name, and registers the project. The web adds git repos only. */
export function AddProjectDialog({
  fetchFolders,
  addProject,
  onAdded,
  onClose,
}: {
  fetchFolders: FetchFolders
  addProject: PostAddProject
  /** Runs after the server accepted the add, new or already registered. */
  onAdded: (res: AddProjectResult) => void
  onClose: () => void
}) {
  const [folder, setFolder] = useState("")
  const [name, setName] = useState("")
  const [entries, setEntries] = useState<FolderEntry[]>([])
  const typed = useRef<string | undefined>(undefined)
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const problem = refusal ? refusalText(refusal) : error

  // Only the answer for the text now in the field may fill the list.
  const complete = (text: string) => {
    typed.current = text
    fetchFolders(text)
      .then((res) => {
        if (typed.current === text) setEntries(res.entries ?? [])
      })
      .catch(() => {
        if (typed.current === text) setEntries([])
      })
  }

  useEffect(() => {
    let live = true
    fetchFolders("~/")
      .then((res) => {
        // The person may have typed before the home path arrived.
        if (!live || typed.current !== undefined) return
        const start = `${res.home.replace(/\/$/, "")}/`
        setFolder(start)
        setEntries(res.entries ?? [])
      })
      .catch(() => {})
    return () => {
      live = false
    }
  }, [fetchFolders])

  const edit = (text: string) => {
    setFolder(text)
    complete(text)
  }

  const submit = () =>
    run(() => addProject({ path: folder.trim(), name: name.trim() }), {
      onDone: onAdded,
    })

  return (
    <Modal
      label="Add project"
      onClose={onClose}
      p="5"
      gap="4"
      w="100%"
      maxW="560px"
      overflowY="auto"
    >
      <Box display="flex" justifyContent="space-between" alignItems="center">
        <Text
          as="h2"
          m="0"
          fontFamily="condensed"
          fontSize="xl"
          fontWeight="700"
          textTransform="uppercase"
        >
          Add project
        </Text>
        <Button emphasis="ghost" tone="muted" aria-label="Close" onClick={onClose}>
          ✕
        </Button>
      </Box>
      <TextBox
        kind="line"
        verbatim
        mono
        name="add-project-folder"
        label="Folder"
        value={folder}
        onChange={(e) => edit(e.currentTarget.value)}
      />
      {entries.length > 0 && (
        <Box
          role="group"
          aria-label="Folders"
          display="grid"
          minWidth="0"
          maxH="40vh"
          overflowY="auto"
        >
          {entries.map((e) => (
            <chakra.button
              key={e.path}
              type="button"
              textAlign="left"
              cursor="pointer"
              py="2"
              px="2"
              minWidth="0"
              overflowWrap="anywhere"
              borderBottomWidth="1px"
              borderColor="hairline"
              onClick={() => edit(`${e.path.replace(/\/$/, "")}/`)}
            >
              {e.name}
            </chakra.button>
          ))}
        </Box>
      )}
      <TextBox
        kind="line"
        verbatim
        // "name" is banned in a text box's label, placeholder and name: iPhone offers Contact AutoFill.
        name="add-project-label"
        label="Label"
        placeholder="Leave empty to use the folder"
        value={name}
        onChange={(e) => setName(e.currentTarget.value)}
      />
      {problem && (
        <Text role="alert" fontSize="sm" color="tone.deadlocked.fg" overflowWrap="anywhere">
          {problem}
        </Text>
      )}
      <Box display="flex" gap="2" justifyContent="flex-end" flexWrap="wrap">
        <Button emphasis="ghost" tone="muted" onClick={onClose}>
          Cancel
        </Button>
        <Button emphasis="main" disabled={pending || folder.trim() === ""} onClick={submit}>
          Add
        </Button>
      </Box>
    </Modal>
  )
}
