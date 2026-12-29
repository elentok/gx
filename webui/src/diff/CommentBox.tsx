import { Box, chakra } from "@chakra-ui/react"
import { useEffect, useRef, type MouseEvent } from "react"
import { TextBox } from "../ui/text-box/TextBox"
import { HintKey } from "./DiffHintBar"

/** A mouse-down on the box's own padding must not move focus or the diff's selection. */
const onBoxMouseDown = (e: MouseEvent<HTMLElement>) => {
  if (!(e.target as Element).closest("textarea, button, input, a")) e.preventDefault()
}

/**
 * The inline comment box, drawn in the diff's annotation row. The library may detach that row's
 * slot when it is far away, without unmounting the box: the mount effects only cover opening, and
 * the observer effect focuses it again when it comes back into view.
 */
export function CommentBox({
  heading,
  text,
  error,
  focusTick,
  onChange,
  onSave,
  onCancel,
}: {
  heading: string
  text: string
  error?: string
  focusTick: number
  onChange: (text: string) => void
  onSave: () => void
  onCancel: () => void
}) {
  const ref = useRef<HTMLTextAreaElement>(null)
  useEffect(() => {
    // A bump of the tick is the page's request to focus again.
    void focusTick
    ref.current?.focus()
  }, [focusTick])
  useEffect(() => {
    ref.current?.scrollIntoView({ block: "nearest" })
  }, [])
  useEffect(() => {
    // The library may detach the row's slot without unmounting React, which drops focus. Coming
    // back into view after having left it is the signal to focus again.
    const el = ref.current
    if (!el || typeof IntersectionObserver === "undefined") return
    let left = false
    const observer = new IntersectionObserver((entries) => {
      // Under load one batch can hold both the leave and the return, oldest first.
      if (entries.some((entry) => !entry.isIntersecting)) left = true
      if (left && entries.at(-1)?.isIntersecting) {
        left = false
        el.focus()
      }
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return (
    <Box
      data-testid="comment-box"
      data-mock-part="composer"
      data-ring-own=""
      mt="[6px]"
      mr="3"
      mb="2"
      ml="[98px]"
      px="3"
      py="2.5"
      bg="surface.raised"
      border="1px solid"
      borderColor="tone.running.fg"
      borderRadius="box"
      onMouseDown={onBoxMouseDown}
      css={{
        "& label": { fontFamily: "mono", fontSize: "12px", color: "{colors.tone.running.fg}" },
        // The mock's own box: sans text on the page surface, the focus shown by the border alone.
        "& textarea": {
          fontFamily: "text",
          fontSize: "14px",
          lineHeight: "1.4",
          bg: "{colors.surface}",
          borderColor: "{colors.border}",
          borderRadius: "{radii.control}",
          boxShadow: "none",
        },
        "& textarea:focus": { borderColor: "{colors.tone.running.fg}" },
      }}
    >
      <TextBox
        ref={ref}
        kind="prose"
        name="comment"
        label={heading}
        value={text}
        invalid={!!error}
        hint={error}
        rows={3}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && e.ctrlKey) {
            e.preventDefault()
            onSave()
          } else if (e.key === "Escape") {
            e.preventDefault()
            onCancel()
          }
        }}
      />
      <Box display="flex" gap="2" mt="2">
        <ActionButton primary onClick={onSave} keys="Ctrl+Enter">
          Save
        </ActionButton>
        <ActionButton onClick={onCancel} keys="Esc">
          Cancel
        </ActionButton>
      </Box>
    </Box>
  )
}

function ActionButton({
  primary,
  keys,
  onClick,
  children,
}: {
  primary?: boolean
  keys: string
  onClick: () => void
  children: string
}) {
  return (
    <chakra.button
      type="button"
      onClick={onClick}
      h="28px"
      px="2.5"
      display="inline-flex"
      alignItems="center"
      gap="2"
      fontSize="12.5px"
      fontWeight="600"
      borderRadius="box"
      border="1px solid"
      borderColor={primary ? "tone.done.fg" : "border"}
      bg={primary ? "tone.done.fg" : "surface.raised"}
      color={primary ? "surface" : "text"}
    >
      {children}
      <HintKey tone={primary ? "solid" : "muted"}>{keys}</HintKey>
    </chakra.button>
  )
}
