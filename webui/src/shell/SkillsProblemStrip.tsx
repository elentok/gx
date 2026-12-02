import { Text } from "@chakra-ui/react"
import { LuPackage } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { Strip } from "../ui/strip/Strip"
import { useCloseMark } from "./useCloseMark"

/** The problem the last `gx server start` skill install hit, until a clean install clears it. */
export function SkillsProblemStrip() {
  const problem = useConnectionState(useConnectionContext()).snapshot?.skills_install_problem
  const [closed, close] = useCloseMark(problem)
  if (!problem || closed) return null
  return (
    <Strip
      tone="waiting"
      icon={<LuPackage />}
      part="skills"
      title="gx could not install its skills"
      detail={<Text overflowWrap="anywhere">{problem}</Text>}
      onClose={close}
    />
  )
}
