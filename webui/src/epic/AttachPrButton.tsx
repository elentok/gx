import { Spinner } from "@chakra-ui/react"
import { useRef } from "react"
import { openConfirm } from "../actions/confirmRequest"
import { postEpicAttachPR } from "../epics/queue"
import { mainHeading } from "../shell/focusMainHeading"
import { Button } from "../ui/button/Button"
import { useWrite } from "../useWrite"

/** Links a PR opened by hand. A merged PR is asked about first, on this button. */
export function AttachPrButton({
  address,
  state,
  label,
  onChanged,
  onAttached,
}: {
  address: string
  state: string
  label: string
  onChanged: () => void
  /** The PR is open and linked: the page moves focus to its PR button. */
  onAttached: () => void
}) {
  const { run, pending } = useWrite()
  const ref = useRef<HTMLButtonElement>(null)

  const post = (confirm?: boolean) =>
    void run(() => postEpicAttachPR({ address, state, confirm }), {
      onDone: (res) => {
        if (res.refused) return
        if (res.confirm_needed) return ask(res.confirm_needed)
        onChanged()
        // A merged epic has no PR to go to.
        if (res.state === "merged") mainHeading()?.focus()
        else onAttached()
      },
    })

  const ask = (title: string) => {
    const anchor = ref.current
    if (!anchor) return
    openConfirm({
      actionId: "attach-pr",
      entityName: address,
      title,
      confirmLabel: "Mark as merged",
      dismissLabel: "Cancel",
      body: { lines: [] },
      surface: { mode: "anchor", anchor },
      onConfirm: () => void post(true),
    })
  }

  return (
    <Button
      ref={ref}
      tone="muted"
      emphasis="secondary"
      data-mock-part="attach-pr"
      disabled={pending}
      onClick={() => post()}
    >
      {pending && <Spinner size="sm" />}
      {pending ? "Attaching…" : label}
    </Button>
  )
}
