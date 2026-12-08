import { useLayoutEffect, useState } from "react"

const memory = new Map<string, unknown>()

/**
 * State that outlives its component, until a reload. It is saved on commit, so a late set on an unmounted
 * component cannot overwrite what a newer one stored. Only one component at a time may use a name.
 */
export function useRemembered<T>(name: string, initial: T) {
  const [value, setValue] = useState<T>(() =>
    memory.has(name) ? (memory.get(name) as T) : initial,
  )
  useLayoutEffect(() => {
    memory.set(name, value)
  }, [name, value])
  return [value, setValue] as const
}

/** For tests, which share one page. */
export const forgetRemembered = () => memory.clear()
