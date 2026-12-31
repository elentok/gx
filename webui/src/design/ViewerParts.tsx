import { Box, chakra, Text } from "@chakra-ui/react"
import { LuTrash2 } from "react-icons/lu"
import type { SessionChatImage } from "../generated/server"
import { MAX_IMAGES } from "./imageLimits"

export const IconButton = chakra("button", {
  base: {
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    color: "white",
    cursor: "pointer",
    minW: "44px",
    h: "44px",
  },
})

const BannerButton = chakra("button", {
  base: {
    h: "36px",
    px: "3",
    borderWidth: "1px",
    borderColor: "whiteAlpha.400",
    borderRadius: "full",
    cursor: "pointer",
    fontWeight: "600",
  },
})

export function ViewerTopBar({
  onClose,
  fileName,
  position,
  readOnly,
  atFit,
  onToggle,
  onRemove,
}: {
  onClose: () => void
  fileName?: string
  position: string
  /** Adds "· read only" to the position line. */
  readOnly: boolean
  atFit: boolean
  onToggle: () => void
  onRemove?: () => void
}) {
  return (
    <Box display="flex" alignItems="center" gap="0.5" pt="2.5" px="2.5" pb="1">
      <IconButton type="button" aria-label="Close viewer" onClick={onClose}>
        ✕
      </IconButton>
      <Box flex="1" textAlign="center" fontSize="sm" lineHeight="1.2" minW="0">
        {fileName && (
          <Text truncate color="white">
            {fileName}
          </Text>
        )}
        <Text as="small" display="block" fontSize="xs" color="whiteAlpha.600">
          <span>{position}</span>
          {readOnly && " · read only"}
        </Text>
      </Box>
      <IconButton
        type="button"
        fontSize="sm"
        fontWeight="600"
        minW="64px"
        h="36px"
        px="3"
        borderWidth="1px"
        borderColor="whiteAlpha.400"
        borderRadius="full"
        onClick={onToggle}
      >
        {atFit ? "Fit" : "100%"}
      </IconButton>
      {onRemove && (
        <IconButton
          type="button"
          aria-label="Remove image"
          data-mock-part="remove"
          onClick={onRemove}
        >
          <LuTrash2 size={20} />
        </IconButton>
      )}
    </Box>
  )
}

export function ViewerBanner({
  status,
  onRetry,
  onRemove,
}: {
  status: "failed" | "uploading"
  onRetry?: () => void
  onRemove?: () => void
}) {
  return (
    <Box
      display="flex"
      alignItems="center"
      gap="1.5"
      mx="3"
      py="2"
      pr="2"
      pl="3"
      borderRadius="box"
      borderWidth="1px"
      borderColor={status === "failed" ? "red.500" : "whiteAlpha.400"}
      bg="blackAlpha.800"
      fontSize="sm"
      data-testid="viewer-banner"
    >
      {status === "failed" ? (
        <>
          <Text flex="1">Upload failed. This image is not sent yet.</Text>
          {onRetry && (
            <BannerButton type="button" onClick={onRetry}>
              Retry
            </BannerButton>
          )}
          {onRemove && (
            <BannerButton type="button" onClick={onRemove}>
              Remove
            </BannerButton>
          )}
        </>
      ) : (
        <>
          <Text>Uploading</Text>
          {/* The upload reports no progress, so the bar only shows that it is working. */}
          <Box
            role="progressbar"
            aria-label="Uploading"
            flex="1"
            h="4px"
            borderRadius="full"
            bg="whiteAlpha.300"
            overflow="hidden"
          >
            <Box h="100%" w="40%" bg="white" animation="indeterminate 1.2s ease-in-out infinite" />
          </Box>
        </>
      )}
    </Box>
  )
}

/** In the viewer it floats above the filmstrip; `inComposer` pins it above the composer, for a removal that closed the viewer. */
export function ViewerToast({
  onUndo,
  inComposer,
  text = "Image removed",
}: {
  onUndo: () => void
  inComposer?: boolean
  text?: string
}) {
  return (
    <Box
      position={inComposer ? "fixed" : "absolute"}
      zIndex={inComposer ? "toast" : undefined}
      left="3"
      right="3"
      bottom="176px"
      display="flex"
      alignItems="center"
      gap="2"
      h="44px"
      pl="3.5"
      pr="1.5"
      borderRadius="box"
      bg="text"
      color="surface"
      fontSize="sm"
      data-testid="viewer-toast"
    >
      <Text flex="1">{text}</Text>
      <chakra.button
        type="button"
        h="36px"
        px="2"
        fontWeight="600"
        textDecoration="underline"
        onClick={onUndo}
      >
        Undo
      </chakra.button>
    </Box>
  )
}

export function ViewerFilmstrip<T extends SessionChatImage>({
  images,
  index,
  source,
  status,
  onSelect,
  onAdd,
  backing,
}: {
  images: T[]
  index: number
  source: (image: T) => string
  status?: (image: T) => "ready" | "uploading" | "failed"
  onSelect: (i: number) => void
  onAdd?: () => void
  backing?: string
}) {
  return (
    <Box
      display="flex"
      gap="2"
      px="3"
      pt="2.5"
      pb="3.5"
      overflowX="auto"
      flexShrink="0"
      borderTopWidth="1px"
      borderColor="rgba(255,255,255,0.12)"
      data-mock-part="filmstrip"
    >
      {images.map((image, i) => (
        <chakra.button
          key={image.id ?? i}
          type="button"
          aria-label={`Show image ${i + 1}`}
          aria-current={i === index ? "true" : undefined}
          data-testid="viewer-thumb"
          w="52px"
          h="52px"
          flexShrink="0"
          borderRadius="control"
          borderWidth="2px"
          borderColor={
            status?.(image) === "failed" ? "red.500" : i === index ? "white" : "transparent"
          }
          opacity={i === index ? 1 : 0.65}
          overflow="hidden"
          bg="whiteAlpha.200"
          onClick={() => onSelect(i)}
        >
          {image.id && !image.placeholder && (
            <img
              src={source(image)}
              alt=""
              draggable={false}
              style={{ width: "100%", height: "100%", objectFit: "cover", background: backing }}
            />
          )}
        </chakra.button>
      ))}
      {onAdd && (
        <chakra.button
          type="button"
          aria-label="Add image"
          data-mock-part="add-image"
          disabled={images.length >= MAX_IMAGES}
          w="52px"
          h="52px"
          flexShrink="0"
          p="0"
          fontSize="xl"
          borderRadius="control"
          borderWidth="1px"
          borderStyle="dashed"
          borderColor="whiteAlpha.500"
          _disabled={{ opacity: 0.4, cursor: "default" }}
          onClick={onAdd}
        >
          +
        </chakra.button>
      )}
    </Box>
  )
}

/** The caption under the picture; the stage's bottom edge carries it. */
export function ViewerHint() {
  return (
    <Box
      position="absolute"
      left="50%"
      bottom="8px"
      transform="translateX(-50%)"
      w="max-content"
      maxW="calc(100% - 24px)"
      textAlign="center"
      fontSize="xs"
      bg="blackAlpha.700"
      borderRadius="control"
      px="10px"
      py="3px"
      pointerEvents="none"
      data-mock-part="viewer-hint"
    >
      Drag to pan · pinch or double-tap to zoom · ← → switch
    </Box>
  )
}
