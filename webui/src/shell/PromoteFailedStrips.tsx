import { Spinner, Text } from "@chakra-ui/react"
import { LuTriangleAlert } from "react-icons/lu"
import { useLocation, useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { postJson } from "../design/open"
import type { UnfinishedPromote } from "../generated/initiative"
import type { DesignRetryPromoteRequest } from "../generated/server"
import { agentPath, designHref, initiativeHref, routePath } from "../hrefs"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import { useWrite } from "../useWrite"
import { useCloseMark } from "./useCloseMark"

const postRetry = postJson("/v1/designs/promote-retry")

// One component per promote, so each has its own close mark and in-flight guard.
function PromoteFailedStrip({ address, error, copy_path }: UnfinishedPromote) {
  const [closed, close] = useCloseMark(error)
  const { run, pending } = useWrite()
  const navigate = useNavigate()
  const { pathname } = useLocation()
  if (closed) return null
  const retry = () => {
    // The old Design page is dead once the promote finishes, so it must not stay in the history.
    const replace = pathname === routePath(designHref(address))
    run(() => postRetry({ epic: address } satisfies DesignRetryPromoteRequest), {
      // A failed attempt answers without epic_created; the snapshot brings its error.
      onDone: ({ epic_created, session }) => {
        if (!epic_created) return
        const to = session ? agentPath(session.id) : routePath(initiativeHref(address))
        navigate(to, { replace })
      },
    })
  }
  return (
    <Strip
      tone="paused"
      icon={<LuTriangleAlert />}
      title="Promote to Initiative did not finish"
      detail={
        <>
          <Text overflowWrap="anywhere">{error}</Text>
          <Text>Initiative: {address}</Text>
          <Text overflowWrap="anywhere">Saved copy: {copy_path}</Text>
        </>
      }
      actions={
        <Button size="sm" emphasis="secondary" disabled={pending} onClick={retry}>
          {pending && <Spinner size="sm" />}
          Try again
        </Button>
      }
      onClose={close}
    />
  )
}

/** One strip per promote that removed its Design and could not create the Initiative. */
export function PromoteFailedStrips() {
  const { snapshot } = useConnectionState(useConnectionContext())
  return snapshot?.unfinished_promotes?.map((p) => <PromoteFailedStrip key={p.address} {...p} />)
}
