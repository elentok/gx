import { Box, Text } from "@chakra-ui/react"
import { useCallback, useState, type ReactNode } from "react"
import { LuCopy, LuExternalLink } from "react-icons/lu"
import { copyText } from "../clipboard"
import { Button } from "../ui/button/Button"
import { TextBox } from "../ui/text-box/TextBox"

interface Props {
  link: string
  code: string
  onCodeChange: (code: string) => void
  /** Enter in the code field. */
  onSubmit: () => void
  checking: boolean
  badCode: boolean
  /** Shown under the code field, as is. */
  problem?: string
}

/** The two steps of a sign-in that has its link: open Claude's page, then paste the code it shows. */
export function SignInSteps({
  link,
  code,
  onCodeChange,
  onSubmit,
  checking,
  badCode,
  problem,
}: Props) {
  const [copyFailed, setCopyFailed] = useState(false)
  // Stable, so typing in the code field does not move the selection back to the link.
  const select = useCallback((node: HTMLElement | null) => {
    if (node) window.getSelection()?.selectAllChildren(node)
  }, [])
  const copy = async () => setCopyFailed(!(await copyText(link, null)))

  return (
    <>
      <Step number={1} title="Sign in on Claude's page">
        <Box display="flex" flexWrap="wrap" gap="2">
          <Button asChild size="sm">
            <a href={link} target="_blank" rel="noopener noreferrer">
              <LuExternalLink aria-hidden />
              Open sign-in page
            </a>
          </Button>
          <Button size="sm" emphasis="secondary" tone="muted" onClick={copy}>
            <LuCopy aria-hidden />
            Copy link
          </Button>
        </Box>
        {copyFailed && (
          <Text ref={select} fontSize="sm" overflowWrap="anywhere">
            {link}
          </Text>
        )}
        <Text fontSize="sm" color="text.muted">
          You can do this on any device.
        </Text>
      </Step>
      <Step number={2} title="Paste the code that page shows">
        <Box data-mock-part="code">
          <TextBox
            kind="line"
            verbatim
            label="Code"
            name="claude-code"
            placeholder="Paste the code here"
            value={code}
            onChange={(e) => onCodeChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") onSubmit()
            }}
            disabled={checking}
            invalid={badCode}
          />
        </Box>
        {problem && (
          <Text
            role="alert"
            fontSize="sm"
            color="tone.paused.fg"
            whiteSpace="pre-wrap"
            overflowWrap="anywhere"
            data-mock-part="problem"
          >
            {problem}
          </Text>
        )}
      </Step>
    </>
  )
}

function Step({ number, title, children }: { number: number; title: string; children: ReactNode }) {
  return (
    <Box display="flex" gap="3" data-mock-part={`step-${number}`}>
      <Box
        w="24px"
        h="24px"
        flexShrink={0}
        borderRadius="full"
        bg="tone.running.bg"
        color="tone.running.fg"
        fontSize="xs"
        fontWeight="600"
        display="flex"
        alignItems="center"
        justifyContent="center"
      >
        {number}
      </Box>
      <Box flex="1" minW="0" display="flex" flexDirection="column" gap="2">
        <Text fontWeight="600">{title}</Text>
        {children}
      </Box>
    </Box>
  )
}
