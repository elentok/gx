import { Box, Heading } from "@chakra-ui/react"
import { useState, type ReactNode } from "react"
import { MAIN_HEADING_ATTR } from "../shell/focusMainHeading"
import { MascotToggle } from "../shell/MascotToggle"
import { useShell } from "../shell/ShellContext"
import { useWide } from "../useWide"
import { useClaimHeader } from "./useClaimHeader"
import { usePublishHeaderBottom } from "./usePublishHeaderBottom"

/** The one header every page uses: icon, title, subtitle, actions, then an optional meta bar. It owns the room above it, since the page container has no top padding. */
export function PageHeader({
  title,
  icon,
  subtitle,
  actions,
  inline,
  meta,
  metaFlush,
  separator,
  wrapSubtitle,
  children,
}: {
  title: string
  /** The large icon left of the title. */
  icon?: ReactNode
  /** One truncated line of text under the title. Nothing renders when it is empty. */
  subtitle?: ReactNode
  /** Page controls at the right edge: the progress ring or status icon first, then the "..." menu. */
  actions?: ReactNode
  /** Content right after the title, on the same line even when the title wraps. */
  inline?: ReactNode
  /** The meta bar under a hairline. Nothing renders when it is empty. */
  meta?: ReactNode
  /** Drops the room under the hairline, for a meta bar that has nothing to show. */
  metaFlush?: boolean
  /** A hairline under the header when there is no meta bar (the meta bar draws its own). */
  separator?: boolean
  /** Lets a long subtitle wrap instead of being cut off. */
  wrapSubtitle?: boolean
  children?: ReactNode
}) {
  const wide = useWide()
  // Inside the shell the mascot toggle leads the header; a page icon beside it reads as a second toggle.
  const shell = useShell()
  useClaimHeader()
  const rich = icon || subtitle || actions || inline || shell
  // State, not a ref: the row is another element when the header turns rich or bare.
  const [row, setRow] = useState<HTMLElement | null>(null)
  usePublishHeaderBottom(row)
  const h1 = (
    <Heading
      ref={rich ? undefined : setRow}
      as="h1"
      {...{ [MAIN_HEADING_ATTR]: "" }}
      tabIndex={-1}
      outline="none"
      fontFamily="inherit"
      fontWeight="600"
      fontSize="19px"
      lineHeight="1.2"
      overflowWrap="anywhere"
    >
      {title}
    </Heading>
  )
  return (
    <Box mt="4">
      {rich ? (
        <Box
          ref={setRow}
          display="flex"
          flexWrap="wrap"
          alignItems={subtitle ? "flex-start" : "center"}
          gap={wide ? "14px" : "10px"}
        >
          <MascotToggle />
          {icon && !shell ? (
            <Box
              data-testid="page-header-icon"
              flex="none"
              display="flex"
              alignItems="center"
              color="text.dim"
            >
              {icon}
            </Box>
          ) : null}
          {/* A wide action (the Design session button) wraps below instead of squeezing the title. */}
          <Box minW="0" flex="1 1 140px">
            {inline ? (
              <Box display="flex" flexWrap="wrap" alignItems="center" columnGap="8px">
                <Box minW="0" maxW="100%">
                  {h1}
                </Box>
                {inline}
              </Box>
            ) : (
              h1
            )}
            {subtitle ? (
              <Box
                data-testid="page-header-subtitle"
                mt="2px"
                color="text.dim"
                fontSize={wide ? "15px" : "14px"}
                whiteSpace={wrapSubtitle ? "normal" : "nowrap"}
                overflow="hidden"
                textOverflow={wrapSubtitle ? undefined : "ellipsis"}
              >
                {subtitle}
              </Box>
            ) : null}
          </Box>
          {actions ? (
            <Box
              data-testid="page-header-actions"
              flex="none"
              ml="auto"
              display="flex"
              alignItems="center"
              gap="10px"
            >
              {actions}
            </Box>
          ) : null}
        </Box>
      ) : (
        h1
      )}
      {meta ? (
        <Box
          data-testid="page-header-meta"
          mt="10px"
          pt={metaFlush ? "0" : "8px"}
          borderTopWidth="1px"
          borderColor="hairline"
        >
          {meta}
        </Box>
      ) : separator ? (
        <Box
          data-testid="page-header-separator"
          mt="10px"
          borderTopWidth="1px"
          borderColor="hairline"
        />
      ) : null}
      {children}
    </Box>
  )
}
