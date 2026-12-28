import {
  type PresentationPart,
  PresentationPartTypeCards,
  PresentationPartTypeDiagram,
  PresentationPartTypeImage,
  PresentationPartTypeList,
  PresentationPartTypeTable,
  PresentationPartTypeText,
} from "../generated/presentationlist"

type Fields = Record<string, unknown>

const isObject = (v: unknown): v is Fields => typeof v === "object" && v !== null
const isString = (v: unknown) => typeof v === "string"
const isOptionalString = (v: unknown) => v === undefined || isString(v)
const isStrings = (v: unknown) => Array.isArray(v) && v.every(isString)

const drawable: Record<string, (part: Fields) => boolean> = {
  [PresentationPartTypeText]: (p) => isString(p.text) && isOptionalString(p.lead),
  [PresentationPartTypeList]: (p) =>
    isStrings(p.items) && (p.ordered === undefined || typeof p.ordered === "boolean"),
  [PresentationPartTypeCards]: (p) =>
    Array.isArray(p.cards) &&
    p.cards.every((c) => isObject(c) && isString(c.title) && isString(c.text)),
  [PresentationPartTypeTable]: (p) =>
    isStrings(p.head) && Array.isArray(p.rows) && p.rows.every(isStrings),
  [PresentationPartTypeDiagram]: (p) => isString(p.source),
  [PresentationPartTypeImage]: (p) =>
    isString(p.src) && isString(p.alt) && isOptionalString(p.caption),
}

/** Whether a part has a known type and the fields to draw it from. A limit is not checked. */
export function canShow(part: PresentationPart): boolean {
  const fields: unknown = part
  if (!isObject(fields)) return false
  const type = String(fields.type)
  return Object.hasOwn(drawable, type) && drawable[type](fields)
}
