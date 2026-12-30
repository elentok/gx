export const MAX_IMAGES = 10
export const MAX_IMAGE_BYTES = 20 * 1024 * 1024

export const MSG_MAX_IMAGES = "Max 10 files"
export const MSG_TOO_LARGE = "Too large, max 20 MB"

function startsWith(b: Uint8Array, sig: number[], at = 0): boolean {
  return sig.every((v, i) => b[at + i] === v)
}

/** PNG, JPEG, GIF or WebP decided from the file's first bytes; the name and MIME type are ignored. */
export function isSupportedImageBytes(b: Uint8Array): boolean {
  return (
    startsWith(b, [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]) ||
    startsWith(b, [0xff, 0xd8, 0xff]) ||
    startsWith(b, [0x47, 0x49, 0x46, 0x38]) ||
    (startsWith(b, [0x52, 0x49, 0x46, 0x46]) && startsWith(b, [0x57, 0x45, 0x42, 0x50], 8))
  )
}

async function headBytes(file: File): Promise<Uint8Array> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(new Uint8Array(reader.result as ArrayBuffer))
    reader.onerror = () => reject(reader.error)
    reader.readAsArrayBuffer(file.slice(0, 12))
  })
}

/** One picked file: to upload, or refused for its size. `info` marks the ones that are not images, by their bytes. */
export type CheckedFile = { info?: { name: string; size: number } } & (
  | { upload: File; refused?: undefined }
  | { upload?: undefined; refused: string }
)

export interface ImageCheck {
  /** In the order picked, without the files over the count. */
  checked: CheckedFile[]
  /** The line to show for this call, or "". A too large file that is not an image says it on its own chip. */
  error: string
}

/** Runs before any upload. `existing` counts the images already in the draft. */
export async function checkImages(files: File[], existing: number): Promise<ImageCheck> {
  const checked: CheckedFile[] = []
  let accepted = 0
  let error = ""
  let over = false
  for (const file of files) {
    // A file over the count gets no tile at all, only the line.
    if (existing + accepted >= MAX_IMAGES) {
      over = true
      continue
    }
    const image = isSupportedImageBytes(await headBytes(file))
    const info = image ? undefined : { name: file.name, size: file.size }
    if (file.size > MAX_IMAGE_BYTES) {
      checked.push({ refused: MSG_TOO_LARGE, info })
      if (image) error = MSG_TOO_LARGE
    } else {
      checked.push({ upload: file, info })
      accepted++
    }
  }
  return { checked, error: over ? MSG_MAX_IMAGES : error }
}
