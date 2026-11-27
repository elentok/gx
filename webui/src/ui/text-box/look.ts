/** What every typed-in surface shares; also for controls that must look like a text box. */
export const textBoxLook = {
  fontSize: "16px",
  color: "text",
  bg: "surface.raised",
  borderWidth: "1px",
  borderColor: "hairline",
  borderRadius: "control",
  _placeholder: { color: "text.dim" },
} as const

/** The shared look as dropdowns wear it: sunk into the panel, with a stronger, tighter edge. */
export const dropdownLook = {
  ...textBoxLook,
  bg: "surface",
  borderColor: "border",
  px: "3",
} as const
