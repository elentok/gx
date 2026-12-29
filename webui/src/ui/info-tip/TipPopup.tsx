import { Tooltip } from "@chakra-ui/react"
import { useEffect, useState, type ReactNode } from "react"
import { inScratchpad } from "../../scratchpad/mark"
import { TipContent } from "./TipContent"

export interface TipTriggerProps {
  onClick: () => void
  onFocus: () => void
  onBlur: () => void
}

interface Props {
  /** The tooltip text. */
  content: ReactNode
  /** Renders the trigger; spread the handlers on it. */
  children: (props: TipTriggerProps) => ReactNode
}

type TipState = "closed" | "open" | "pinned"

// Controlled, because the installed Chakra Tooltip has no open-on-click prop. A click pins the tip:
// one tap fires focus and then click, so a click that toggled would close what focus just opened.
export function TipPopup({ content, children }: Props) {
  const [state, setState] = useState<TipState>("closed")
  const open = state !== "closed"
  const show = () => setState((s) => (s === "closed" ? "open" : s))
  const close = () => setState("closed")
  // The menu dismisses on Escape in the capture phase, so only a capture listener on window runs
  // first. While the tooltip is open, Escape closes it and goes no further.
  useEffect(() => {
    if (!open) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || inScratchpad(e.target)) return
      e.stopImmediatePropagation()
      setState("closed")
    }
    window.addEventListener("keydown", onKeyDown, true)
    return () => window.removeEventListener("keydown", onKeyDown, true)
  }, [open])
  return (
    <Tooltip.Root
      open={open}
      // Chakra asks to close on pointer leave, among others; a pinned tip ignores that.
      onOpenChange={(e) => (e.open ? show() : setState((s) => (s === "pinned" ? s : "closed")))}
      closeOnClick={false}
      closeOnPointerDown={false}
      openDelay={0}
      closeDelay={0}
      interactive
    >
      <Tooltip.Trigger asChild>
        {children({
          onClick: () => setState((s) => (s === "pinned" ? "closed" : "pinned")),
          onFocus: show,
          onBlur: close,
        })}
      </Tooltip.Trigger>
      <TipContent>{content}</TipContent>
    </Tooltip.Root>
  )
}
