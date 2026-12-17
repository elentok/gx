import { Box } from "@chakra-ui/react"
import { useEffect, useRef, type MouseEvent } from "react"
import { TextBox } from "../ui/text-box/TextBox"

/** A mouse-down on the box's own padding must not move focus or the diff's selection. */
const onBoxMouseDown = (e: MouseEvent<HTMLElement>) => {
  if (!(e.target as Element).closest("textarea, button, input, a")) e.preventDefault()
}

/**
 * The inline comment box. It is drawn by the diff's annotation row, which the library removes when
 * the row is far away, so it mounts again with the page-held text: the mount effect focuses and
 * scrolls it, which covers both "scroll on open" and "focus again".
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
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) left = true
      else if (left) {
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
      p="3"
      bg="surface.raised"
      borderY="1px solid"
      borderColor="border"
      onMouseDown={onBoxMouseDown}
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
    </Box>
  )
}
