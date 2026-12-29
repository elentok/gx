/** Marks the button the session model picker anchors to; the value is the session id. */
export const MODEL_BUTTON_ATTR = "data-model-button"

/** The model button of one session, so another session's button never counts. */
export const findModelButton = (sessionId: string) =>
  [...document.querySelectorAll<HTMLElement>(`[${MODEL_BUTTON_ATTR}]`)].find(
    (el) => el.getAttribute(MODEL_BUTTON_ATTR) === sessionId,
  ) ?? null
