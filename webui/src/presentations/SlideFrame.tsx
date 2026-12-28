import { Box } from "@chakra-ui/react"
import { type ReactNode, useLayoutEffect, useRef, useState } from "react"

const width = 1280
const height = 720

/**
 * Lays its content out on a fixed 16:9 canvas and scales it to the box it is in, so line breaks
 * are the same at every size.
 */
export function SlideFrame({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const [scale, setScale] = useState(1)

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const read = () => setScale(el.clientWidth / width)
    read()
    if (typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver(read)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  return (
    <Box ref={box} position="relative" w="full" aspectRatio={width / height} overflow="hidden">
      <Box
        position="absolute"
        top="0"
        left="0"
        w={`${width}px`}
        h={`${height}px`}
        transformOrigin="0 0"
        style={{ transform: `scale(${scale})` }}
        bg="surface"
        color="text"
        fontFamily="text"
        fontWeight="400"
        textAlign="left"
        overflowWrap="anywhere"
      >
        {children}
      </Box>
    </Box>
  )
}
