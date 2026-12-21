export interface BionicPiece {
  text: string
  bold: boolean
}

// A token is letters/digits/marks; an apostrophe (ASCII or typographic) joins
// two letter runs. Tokens with a digit are rejected later and stay plain.
const TOKEN = /[\p{L}\p{M}\p{Nd}]+(?:['’][\p{L}\p{M}\p{Nd}]+)*/gu
const DIGIT = /\p{Nd}/u
const LETTER = /\p{L}/u
const MARK = /\p{M}/u
const ALLOWED_SCRIPT = /^[\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Script=Hebrew}]$/u

function boldLetterCount(letters: number): number {
  return letters <= 3 ? 1 : Math.round(letters * 0.4)
}

// Returns the length (UTF-16 units) of the bold lead, or 0 for a plain token.
function leadLength(token: string): number {
  if (DIGIT.test(token)) return 0
  const chars = Array.from(token)
  const letters = chars.filter((c) => LETTER.test(c))
  if (letters.length === 0 || !letters.every((c) => ALLOWED_SCRIPT.test(c))) {
    return 0
  }
  const want = boldLetterCount(letters.length)
  let seen = 0
  let length = 0
  for (const c of chars) {
    if (seen === want && !MARK.test(c)) break
    length += c.length
    if (LETTER.test(c)) seen++
  }
  return length
}

export function splitBionic(input: string): BionicPiece[] {
  const pieces: BionicPiece[] = []
  const push = (text: string, bold: boolean) => {
    if (!text) return
    const prev = pieces[pieces.length - 1]
    if (prev && !prev.bold && !bold) prev.text += text
    else pieces.push({ text, bold })
  }
  let last = 0
  for (const match of input.matchAll(TOKEN)) {
    const token = match[0]
    const start = match.index
    push(input.slice(last, start), false)
    const lead = leadLength(token)
    push(token.slice(0, lead), true)
    push(token.slice(lead), false)
    last = start + token.length
  }
  push(input.slice(last), false)
  return pieces
}
