import { createContext, useContext, useEffect, useState } from "react"

/** Overrides the viewport width, so the gallery can show the phone layout on a wide page. */
export const WideContext = createContext<boolean | undefined>(undefined)

/** Phone below 640px, tablet from 640px, desktop from 992px (Chakra's `sm` and `lg`). */
export type Device = "phone" | "tablet" | "desktop"

/** Overrides the device type, so the gallery can show a tablet on a wide page. */
export const DeviceContext = createContext<Device | undefined>(undefined)

function mediaQuery(query: string) {
  return typeof window.matchMedia === "function" ? window.matchMedia(query) : undefined
}

function useMedia(query: string, fallback: boolean) {
  const [matches, setMatches] = useState(() => mediaQuery(query)?.matches ?? fallback)
  useEffect(() => {
    const m = mediaQuery(query)
    if (!m) return
    const on = () => setMatches(m.matches)
    setMatches(m.matches)
    m.addEventListener("change", on)
    return () => m.removeEventListener("change", on)
  }, [query])
  return matches
}

/** Viewport width of 640px and up, whatever the device or pointer. Without matchMedia (tests) true. */
export const useMinSmWidth = () => useMedia("(min-width: 640px)", true)

/** Without matchMedia (tests) the device is desktop. */
export const useDevice = (): Device => {
  const forced = useContext(DeviceContext)
  const tablet = useMedia("(min-width: 40em)", true)
  const desktop = useMedia("(min-width: 62em)", true)
  return forced ?? (desktop ? "desktop" : tablet ? "tablet" : "phone")
}

export const useWide = () => {
  const forced = useContext(WideContext)
  const device = useDevice()
  return forced ?? device !== "phone"
}

/** Overrides the primary pointer, so the gallery and tests can show the touch layout with a mouse. */
export const CoarsePointerContext = createContext<boolean | undefined>(undefined)

/** True when the primary pointer is touch. Without matchMedia (tests) it is false. */
export const useCoarsePointer = () => {
  const forced = useContext(CoarsePointerContext)
  const coarse = useMedia("(pointer: coarse)", false)
  return forced ?? coarse
}

/** Overrides whether the primary input can hover, so the gallery and tests can show the phone sheet with a mouse. */
export const CannotHoverContext = createContext<boolean | undefined>(undefined)

/** True when the primary input cannot hover (decision 10: `(hover: none)`, never a user-agent check). Without matchMedia (tests) it is false. */
export const useCannotHover = () => {
  const forced = useContext(CannotHoverContext)
  const none = useMedia("(hover: none)", false)
  return forced ?? none
}
