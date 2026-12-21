// The one definition of the bold lead span. `BionicText` (React) and `rehypeBionic` (hast) both build from it.
// 600 is the weight of `strong` in `Markdown`, so a bionic lead looks like bold text in the chat.
export const BOLD_WEIGHT = 600

// A span, not strong or b: the bold start is a look, not emphasis.
export const BIONIC_MARKER = { attr: "data-bionic", prop: "dataBionic" } as const
