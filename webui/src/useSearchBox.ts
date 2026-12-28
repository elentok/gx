import { useState } from "react"
import { useNavigationType } from "react-router"
import { useOnChange } from "./hooks"

/**
 * The text of a filter box whose search is in the URL. The box is not bound to the URL: the router applies a URL change
 * in a transition, which would move the caret. A list page only replaces the URL, and such a write can land after the
 * next key press, so the box takes the URL's text only from Back, Forward or a link.
 */
export function useSearchBox(search: string) {
  const [typed, setTyped] = useState(search)
  const navigation = useNavigationType()
  useOnChange(search, () => void (navigation !== "REPLACE" && setTyped(search)))
  return [typed, setTyped] as const
}
