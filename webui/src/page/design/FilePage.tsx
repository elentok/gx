import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { IconButton } from "../../design/ViewerParts"
import type { PromptFile } from "../../generated/server"
import { useLatest } from "../../hooks"
import { Modal } from "../../ui/modal/Modal"
import { chipSize, fileIcon } from "./FileChips"

const extension = (name: string) =>
  name.includes(".") ? name.slice(name.lastIndexOf(".") + 1).toUpperCase() : "FILE"

/** A read-only full-screen view of a sent message's files: arrows step and stop at the ends, Close and Escape return to the page and focus to where it opened. */
export function FilePage({
  files,
  start,
  onClose,
}: {
  files: PromptFile[]
  start: number
  onClose: () => void
}) {
  const [opener] = useState(() => document.activeElement)
  useEffect(
    () => () => {
      if (opener instanceof HTMLElement) opener.focus()
    },
    [opener],
  )
  const [index, setIndex] = useState(start)
  const last = files.length - 1
  const file = files[index]

  const onKey = useLatest((e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return
    if (e.key === "ArrowRight" && index < last) setIndex(index + 1)
    else if (e.key === "ArrowLeft" && index > 0) setIndex(index - 1)
  })
  useEffect(() => {
    const handler = (e: KeyboardEvent) => onKey.current(e)
    window.addEventListener("keydown", handler)
    return () => window.removeEventListener("keydown", handler)
  }, [])

  const Icon = fileIcon(file.name)
  const stepButton = (label: string, to: number, side: "left" | "right") => (
    <IconButton
      type="button"
      aria-label={label}
      position="absolute"
      {...{ [side]: "1.5" }}
      top="50%"
      transform="translateY(-50%)"
      borderRadius="full"
      bg="whiteAlpha.200"
      fontSize="xl"
      onClick={() => setIndex(to)}
    >
      {side === "left" ? "‹" : "›"}
    </IconButton>
  )

  return (
    <Modal
      label="File"
      onClose={onClose}
      bg="black"
      color="white"
      borderWidth="0"
      backdrop={{ p: "0", bg: "black" }}
      w="100%"
      h="100%"
      borderRadius="0"
      p="0"
      gap="0"
      position="relative"
      outline="none"
      _focusVisible={{ boxShadow: "none", outline: "none" }}
    >
      <Box display="flex" alignItems="center" p="10px">
        <IconButton type="button" aria-label="Close viewer" onClick={onClose}>
          ✕
        </IconButton>
        <Box flex="1" minW="0" textAlign="center" fontSize="sm" lineHeight="1.2">
          <Text truncate>{file.name}</Text>
          <Text fontSize="xs" color="whiteAlpha.600">
            File {index + 1} of {files.length} · read only
          </Text>
        </Box>
        <Box w="44px" h="44px" />
      </Box>
      <Box
        flex="1"
        minH="0"
        display="flex"
        flexDirection="column"
        alignItems="center"
        justifyContent="center"
        gap="12px"
        // Clears the step buttons, which lie over the edges of this block.
        px="56px"
      >
        <Icon size={64} aria-hidden />
        <Text textAlign="center" wordBreak="break-all">
          {file.name}
        </Text>
        <Text fontSize="sm" color="whiteAlpha.700">
          {extension(file.name)}
          {file.size !== undefined && ` · ${chipSize(file.size)}`}
        </Text>
        <Text fontSize="sm" color="whiteAlpha.600">
          No preview for this file
        </Text>
      </Box>
      {index > 0 && stepButton("Previous file", index - 1, "left")}
      {index < last && stepButton("Next file", index + 1, "right")}
      <Box
        display="flex"
        flexShrink="0"
        gap="8px"
        p="12px"
        overflowX="auto"
        borderTopWidth="1px"
        borderColor="rgba(255,255,255,0.16)"
      >
        {files.map((f, i) => {
          const TileIcon = fileIcon(f.name)
          return (
            <chakra.button
              key={f.id}
              type="button"
              aria-label={`Show ${f.name}`}
              aria-current={i === index ? "true" : undefined}
              title={f.name}
              display="flex"
              flexDirection="column"
              alignItems="center"
              justifyContent="center"
              gap="2px"
              w="52px"
              h="52px"
              flexShrink="0"
              borderRadius="control"
              borderWidth="1px"
              borderColor="#3d4654"
              bg="surface"
              opacity={i === index ? 1 : 0.6}
              cursor="pointer"
              onClick={() => setIndex(i)}
            >
              <TileIcon size={20} aria-hidden />
              <Box as="span" fontSize="10px" fontWeight="700" lineHeight="1">
                {extension(f.name)}
              </Box>
            </chakra.button>
          )
        })}
      </Box>
    </Modal>
  )
}
