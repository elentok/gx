import { useEffect, type RefObject } from "react"
import { isIOS, isMac } from "../platform"
import { hasLayer } from "../ui/modal/layers"
import { toggleScratchpad } from "./openStore"

/**
 * Cmd+O on a Mac or iPad, Ctrl+O elsewhere, in text fields too. `ownLayer` says whether the topmost
 * layer is the Scratchpad itself, as on a phone.
 */
export function useScratchpadKey(ownLayer: RefObject<(() => boolean) | null>) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const apple = isMac() || isIOS()
      const mod = apple ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
      if (!mod || e.shiftKey || e.altKey || e.key.toLowerCase() !== "o") return
      // Stopped even when nothing toggles, so the browser never opens its Open File window.
      e.preventDefault()
      // The rest screen is no layer, and keys aimed inside it reach the window.
      if (hasLayer() && !ownLayer.current?.()) return
      // The Stop and Send confirms are no layer either.
      if (document.querySelector('[role="alertdialog"]')) return
      if (document.querySelector("[data-rest-screen]")) return
      // Off a Mac, Ctrl+O belongs to vim.
      if (!apple && e.target instanceof Element && e.target.closest("[data-vi-mode]")) return
      toggleScratchpad()
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [ownLayer])
}
