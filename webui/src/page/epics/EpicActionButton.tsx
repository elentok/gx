import { Spinner } from "@chakra-ui/react"
import type { Ref } from "react"
import { Button, type ButtonEmphasis, type ButtonSize } from "../../ui/button/Button"
import type { Tone } from "../../ui/tone"
import type { ToastSpec } from "../../ui/toaster"
import { useWrite } from "../../useWrite"
import type { EpicWriteResult, PostEpicWrite } from "../../epics/queue"

interface Props {
  address: string
  state: string
  post: PostEpicWrite
  label: string
  tone?: Tone
  emphasis?: ButtonEmphasis
  pendingLabel: string
  /** Off for a write that runs a text ticket: the label alone says it is working. */
  spinner?: boolean
  tooltip?: string
  /** A toast for a success the page does not show by itself. */
  success?: (res: EpicWriteResult) => ToastSpec | undefined
  onDone: () => void
  size?: ButtonSize
  mockPart?: string
  ref?: Ref<HTMLButtonElement>
}

/** A POST button for an epic write: it sends the state the view shows; the outcome shows in a toast. */
export function EpicActionButton({
  address,
  state,
  post,
  label,
  tone = "running",
  emphasis,
  pendingLabel,
  spinner = true,
  tooltip,
  success,
  onDone,
  size,
  mockPart,
  ref,
}: Props) {
  const { run, pending } = useWrite()
  return (
    <Button
      ref={ref}
      size={size}
      data-mock-part={mockPart}
      tone={tone}
      emphasis={emphasis}
      title={tooltip}
      disabled={pending}
      onClick={() => run(() => post({ address, state }), { onDone, success })}
    >
      {pending && spinner && <Spinner size="sm" />}
      {pending ? pendingLabel : label}
    </Button>
  )
}
