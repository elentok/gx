import { Text } from "@chakra-ui/react"
import { LuPackage } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { Strip } from "../ui/strip/Strip"
import { useCloseMark } from "./useCloseMark"

/** Web dependency installs fail while node is not on the gx server's PATH. */
export function NodeMissingStrip() {
  const missing = !!useConnectionState(useConnectionContext()).snapshot?.node_missing
  const [closed, close] = useCloseMark(missing)
  if (!missing || closed) return null
  return (
    <Strip
      tone="waiting"
      icon={<LuPackage />}
      part="node"
      title="node is not on the gx server's PATH"
      detail={
        // The global reset sets break-word on each element, so the Strip's value is not inherited.
        <Text overflowWrap="anywhere">
          Installing web dependencies will fail. Run `gx server install` from a shell that has node.
        </Text>
      }
      onClose={close}
    />
  )
}
