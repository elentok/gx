import { useSyncExternalStore } from "react"

/** A module-level store of one value per key, in memory only: a reload clears it. */
export function createKeyedStore<T>() {
  const values = new Map<string, T>()
  const listeners = new Set<() => void>()
  const emit = () => {
    for (const l of listeners) l()
  }
  const subscribe = (l: () => void) => {
    listeners.add(l)
    return () => void listeners.delete(l)
  }

  return {
    set(key: string, value: T) {
      values.set(key, value)
      emit()
    },
    delete(key: string) {
      if (values.delete(key)) emit()
    },
    clear() {
      values.clear()
      emit()
    },
    useValue: (key: string): T | undefined =>
      useSyncExternalStore(
        subscribe,
        () => values.get(key),
        () => undefined,
      ),
  }
}
