const faces = ['400 16px "Saira"', '500 16px "Saira"', '600 16px "Saira Condensed"']

/**
 * Resolves when the slide fonts are loaded; measure text and draw diagrams after it. A font that
 * fails to load still resolves, so the slide is drawn with the fallback.
 */
export async function loadSlideFonts(): Promise<void> {
  if (!document.fonts) return
  await Promise.allSettled(faces.map((face) => document.fonts.load(face)))
}
