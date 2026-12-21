import { useSyncExternalStore } from "react"

// Bionic reading is per device, so it lives in localStorage and not on the server.
const KEY = "gx.bionic-reading"

const listeners = new Set<() => void>()

// The storage event covers other tabs; `listeners` covers this one.
function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  window.addEventListener("storage", listener)
  return () => {
    listeners.delete(listener)
    window.removeEventListener("storage", listener)
  }
}

// Storage can throw (private window, blocked site data); that reads as off.
function read(): boolean {
  try {
    return localStorage.getItem(KEY) === "on"
  } catch {
    return false
  }
}

export function setBionicReading(on: boolean): void {
  try {
    localStorage.setItem(KEY, on ? "on" : "off")
  } catch {
    return
  }
  for (const listener of listeners) listener()
}

export function useBionicReading(): boolean {
  return useSyncExternalStore(subscribe, read)
}
