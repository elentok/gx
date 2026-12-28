import { useEffect, useRef, useState } from "react"

function exitBrowserFullScreen() {
  if (document.fullscreenElement) void document.exitFullscreen().catch(() => {})
}

/**
 * The full screen overlay's open state, with the browser's own full screen beside it where there is
 * one. An iPhone has none, and a refused request leaves the overlay alone on screen.
 */
export function useFullScreen() {
  const [full, setFull] = useState(false)
  // Read by the request's answer, which can come after the overlay has closed.
  const wanted = useRef(false)

  // Called from the click itself: a browser grants full screen only during a user gesture.
  const enter = () => {
    wanted.current = true
    setFull(true)
    // The whole page, not the overlay, so that dialogs (in the body) still show.
    document.documentElement.requestFullscreen?.().then(
      () => {
        if (!wanted.current) exitBrowserFullScreen()
      },
      () => {},
    )
  }
  const leave = () => {
    wanted.current = false
    setFull(false)
    exitBrowserFullScreen()
  }

  useEffect(() => {
    const onChange = () => {
      if (document.fullscreenElement) return
      wanted.current = false
      setFull(false)
    }
    document.addEventListener("fullscreenchange", onChange)
    return () => {
      document.removeEventListener("fullscreenchange", onChange)
      wanted.current = false
      exitBrowserFullScreen()
    }
  }, [])

  return { full, enter, leave }
}
