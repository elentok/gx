import { Box, Link, Portal, Toast, Toaster, createToaster } from "@chakra-ui/react"
import type { ComponentProps } from "react"

import { PAGE_HEADER_BOTTOM_VAR } from "../page/usePublishHeaderBottom"
import { Button } from "./button/Button"

const GAP = "1rem"

// At the top, so a toast never covers a bottom control such as Send; it starts under the sticky strips, and under
// the page header while that is on screen.
export const toaster = createToaster({
  placement: "top-end",
  pauseOnPageIdle: true,
  offsets: {
    top: `calc(max(var(${PAGE_HEADER_BOTTOM_VAR}, 0px), var(--shell-strips-height, 0px)) + ${GAP})`,
    right: GAP,
    bottom: GAP,
    left: GAP,
  },
})

export interface ToastSpec {
  type: "success" | "error" | "warning" | "info"
  title: string
  link?: { href: string; label: string }
  description?: string
  /** Showing the same id again updates that toast instead of adding one. */
  id?: string
  /** Stays until the close button or code removes it. */
  persistent?: boolean
  /** Buttons under the text, then a Dismiss button; each click also dismisses the toast. */
  actions?: { label: string; onClick: () => void }[]
  /** A raised card with an amber left edge instead of a filled alert; the close button stays. */
  card?: boolean
  /** Runs when the toast starts closing, from the close button or a dismiss. */
  onClose?: () => void
}

export function showToast({
  type,
  title,
  link,
  description,
  id,
  persistent,
  actions,
  card,
  onClose,
}: ToastSpec) {
  // Chakra spreads these over its defaults, so an undefined id or duration would erase them.
  toaster.create({
    ...(id && { id }),
    ...(persistent && { duration: Infinity }),
    ...((actions || card) && { meta: { actions, card } }),
    ...(onClose && {
      onStatusChange: ({ status }: { status: string }) => {
        if (status === "unmounted") onClose()
      },
    }),
    type,
    title,
    description: link ? <Link href={link.href}>{link.label}</Link> : description,
  })
}

type ToastOf = Parameters<NonNullable<ComponentProps<typeof Toaster>["children"]>>[0]

function renderToast(toast: ToastOf) {
  const actions = toast.meta?.actions as ToastSpec["actions"]
  const card = toast.meta?.card as boolean | undefined
  const raised = !!actions || !!card
  // A toast with buttons is a raised card like the Dev popover, not a filled alert.
  return (
    <Toast.Root
      width={{ sm: actions ? "320px" : "sm" }}
      {...(raised && {
        bg: "surface.raised",
        color: "text",
        borderWidth: "1px",
        borderColor: "border",
      })}
      {...(card && { borderLeftWidth: "3px", borderLeftColor: "tone.waiting.fg" })}
    >
      {!raised && <Toast.Indicator />}
      <Box minW="0" flex="1">
        {toast.title && (
          <Toast.Title {...(raised && { fontWeight: "700", fontSize: "14px" })}>
            {toast.title}
          </Toast.Title>
        )}
        {toast.description && (
          // A long body scrolls inside the toast so the buttons stay on screen.
          <Toast.Description maxH="30vh" overflowY="auto" overflowWrap="anywhere">
            {toast.description}
          </Toast.Description>
        )}
        {actions && (
          <Box display="flex" gap="1.5" flexWrap="wrap" mt="2">
            {actions.map((a, i) => (
              <Button
                key={a.label}
                size="sm"
                emphasis="secondary"
                borderColor={i === actions.length - 1 ? "tone.running.fg" : undefined}
                onClick={() => {
                  a.onClick()
                  toaster.dismiss(toast.id)
                }}
              >
                {a.label}
              </Button>
            ))}
            <Button size="sm" emphasis="ghost" tone="muted" onClick={() => toaster.dismiss(toast.id)}>
              Dismiss
            </Button>
          </Box>
        )}
      </Box>
      {/* A toast with buttons has a Dismiss button, so the tiny x would repeat it. */}
      {!actions && <Toast.CloseTrigger />}
    </Toast.Root>
  )
}

/** Mount once under the ChakraProvider. */
export function AppToaster() {
  return (
    <Portal>
      <Toaster toaster={toaster} insetInline={{ smDown: "4" }}>
        {renderToast}
      </Toaster>
    </Portal>
  )
}
