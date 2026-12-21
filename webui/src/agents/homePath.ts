/** Shows a leading home directory as "~". Matches only at a path boundary; unknown home keeps the path. */
export function tildePath(path: string, home: string | undefined): string {
  const h = home?.replace(/\/+$/, "")
  if (!h) return path
  if (path === h) return "~"
  return path.startsWith(`${h}/`) ? `~${path.slice(h.length)}` : path
}
