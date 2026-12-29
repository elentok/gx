import { mainHeading } from "../shell/focusMainHeading"

const FOCUSABLE = "a[href], button, input, select, textarea, [tabindex]"

/** Focuses the first settings row's control, so a removed button does not drop the keyboard to the page start. */
export function focusContent() {
  const content = document.querySelector<HTMLElement>("[data-settings-content]")
  const rows = content?.querySelectorAll<HTMLElement>("[data-setting-control]") ?? []
  for (const row of rows) {
    const control = row.matches(FOCUSABLE) ? row : row.querySelector<HTMLElement>(FOCUSABLE)
    if (control) return control.focus()
  }
  // Checks, Models and read-only pages have no marked row. A negative tabindex is no control.
  const first = content?.querySelector<HTMLElement>(
    `:is(${FOCUSABLE}):not(:disabled, [tabindex="-1"])`,
  )
  const target = first ?? mainHeading()
  target?.focus()
}
