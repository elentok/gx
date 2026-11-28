/** "m:ss": minutes keep counting past 59, and part seconds round down. */
export function formatBuildTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`
}
