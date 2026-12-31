// The only code that formats a model for display. Components take a ModelLabel,
// so tsc rejects a raw ID. Rules: docs/specs/better-epic-header.md "Model names".

declare const modelLabelBrand: unique symbol
export type ModelLabel = string & { readonly [modelLabelBrand]: true }

const label = (text: string) => text as ModelLabel

const CLAUDE_ALIASES = new Set(["opus", "sonnet", "haiku", "fable"])
const HARNESS_NAMES = { claude: "Claude", codex: "Codex" } as const
type KnownHarness = keyof typeof HARNESS_NAMES

const capitalise = (word: string) => word.charAt(0).toUpperCase() + word.slice(1)

// Bedrock/Vertex IDs: "us.anthropic.claude-opus-5-5-v1:0" -> "claude-opus-5-5".
function stripCloudPrefix(base: string): string {
  const match = /^(?:[a-z]{2,6}\.)?anthropic\.(claude-.+?)(?:-v\d+(?::\d+)?)?$/.exec(base)
  return match ? match[1] : base
}

function inferHarness(base: string): KnownHarness | undefined {
  if (base.startsWith("claude-") || CLAUDE_ALIASES.has(base)) return "claude"
  if (base.startsWith("gpt-")) return "codex"
  return undefined
}

// The short forms: no harness word, no family prefix.
function prettyClaude(base: string): string | undefined {
  if (CLAUDE_ALIASES.has(base)) return capitalise(base)
  const match = /^claude-([a-z]+)-(\d+(?:-\d+)*)$/.exec(base.replace(/-\d{8}$/, ""))
  if (!match) return undefined
  return `${capitalise(match[1])} ${match[2].replaceAll("-", ".")}`
}

function prettyCodex(base: string): string | undefined {
  if (!base.startsWith("gpt-")) return undefined
  return base
    .split("-")
    .map((w) => (w === "gpt" ? "GPT" : capitalise(w)))
    .join("-")
}

interface Parsed {
  text: string
  known?: KnownHarness
  /** The harness and the short name, when the ID can be prettified. */
  pretty?: { harness: KnownHarness; short: string }
}

function parse(id: string, harness?: string): Parsed {
  const explicit = harness?.toLowerCase()
  const known: KnownHarness | undefined =
    explicit === "claude" || explicit === "codex" ? explicit : undefined
  const text = id.trim()
  if (text === "") return { text, known }

  const suffix = /\[([^\]]*)\]$/.exec(text)
  const base = stripCloudPrefix(suffix ? text.slice(0, suffix.index) : text)
  const oneM = suffix?.[1].toLowerCase() === "1m" ? " (1M)" : ""

  const resolved = known ?? inferHarness(base)
  const short = resolved && (resolved === "claude" ? prettyClaude(base) : prettyCodex(base))
  return {
    text,
    known,
    pretty: resolved && short ? { harness: resolved, short: short + oneM } : undefined,
  }
}

export function modelName(id: string, harness?: string): ModelLabel {
  const { text, known, pretty } = parse(id, harness)
  if (text === "") return label(known ? `${HARNESS_NAMES[known]} CLI default` : "")
  if (pretty) return label(`${HARNESS_NAMES[pretty.harness]} ${pretty.short}`)
  return label(known ? `${HARNESS_NAMES[known]} ${text}` : text)
}

/** The footer's short form: "Opus 5.5", "GPT-5.5-Codex". An ID it cannot prettify stays raw. */
export function modelShortName(id: string, harness?: string): ModelLabel {
  const { text, known, pretty } = parse(id, harness)
  if (text === "") return label(known ? `${HARNESS_NAMES[known]} CLI default` : "")
  return label(pretty ? pretty.short : text)
}

/** The Stats form: "Opus 5.5", "GPT 5.5 Codex", and "Unknown" for spend with no recorded model. */
export function modelStatsName(id: string, harness: string): ModelLabel {
  if (id.trim() === "") return label("Unknown")
  if (id === "codex-auto-review") return label("Codex auto review")
  const short = modelShortName(id, harness)
  return label(short.startsWith("GPT-") ? short.replaceAll("-", " ") : short)
}
