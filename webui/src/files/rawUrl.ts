import { encodePath } from "./viewerUrl"

/** The raw route of a hosted file. `download` asks for an attachment. */
export function rawUrl(path: string, { download = false } = {}): string {
  return `/v1/files${encodePath(path)}${download ? "?download=1" : ""}`
}

/** For a picture that failed to load. Only a 404 means the file is gone; a corrupt image or a 5xx keeps the link live. */
export function markIfGone(path: string, markMissing: ((path: string) => void) | undefined) {
  fetch(rawUrl(path))
    .then((res) => {
      if (res.status === 404) markMissing?.(path)
    })
    .catch(() => {})
}
