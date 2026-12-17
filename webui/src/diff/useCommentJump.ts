import { useCallback, useEffect, useReducer } from "react"
import { useLatest } from "../hooks"
import type { CommentMatch } from "./commentMatch"

type Walk = { at: number; dir: 1 | -1; left: number }
/** `visited` is false until the cursor was moved: a walk from an untouched cursor starts at an end. */
type State = { current: number; visited: boolean; walk?: Walk }
type Action =
  | { type: "go"; at: number }
  | { type: "move"; delta: number; count: number }
  | { type: "start"; dir: 1 | -1; order: number[] }
  | { type: "skip"; order: number[] }

/** The next Comment of the walk, from `from` in prompt order; none once every one was tried. */
function stepWalk(
  order: number[],
  from: number | undefined,
  dir: 1 | -1,
  left: number,
): Walk | undefined {
  const n = order.length
  if (left <= 0 || n === 0) return undefined
  const pos = from === undefined ? -1 : order.indexOf(from)
  const next = pos < 0 ? (dir === 1 ? 0 : n - 1) : (pos + dir + n) % n
  return { at: order[next], dir, left: left - 1 }
}

function reduce(s: State, a: Action): State {
  switch (a.type) {
    case "go":
      return { current: a.at, visited: true }
    case "move":
      return {
        ...s,
        visited: true,
        current: Math.max(0, Math.min(a.count - 1, s.current + a.delta)),
      }
    case "start":
      return {
        ...s,
        walk: stepWalk(a.order, s.visited ? s.current : undefined, a.dir, a.order.length),
      }
    case "skip":
      return s.walk ? { ...s, walk: stepWalk(a.order, s.walk.at, s.walk.dir, s.walk.left) } : s
  }
}

/**
 * The Comments list's one cursor, and the `[` / `]` walk over it in prompt order. The walk waits on
 * a Comment whose patch answer is pending, jumps once it matches and moves on when it is absent.
 */
export function useCommentJump({
  matches,
  order,
  onJump,
}: {
  matches: CommentMatch[]
  /** Comment indexes in prompt order. */
  order: number[]
  onJump: (i: number) => void
}) {
  const [state, dispatch] = useReducer(reduce, { current: 0, visited: false })
  const latest = useLatest({ matches, order, onJump })
  const go = useCallback((i: number) => {
    if (latest.current.matches[i]?.kind !== "matched") return
    dispatch({ type: "go", at: i })
    latest.current.onJump(i)
  }, [])
  const { walk } = state
  useEffect(() => {
    if (!walk) return
    const m = matches[walk.at]
    if (!m || m.kind === "pending") return
    if (m.kind === "matched") go(walk.at)
    else dispatch({ type: "skip", order: latest.current.order })
  }, [walk, matches, go])
  return {
    current: state.current,
    go,
    move: (delta: number, count: number) => dispatch({ type: "move", delta, count }),
    walk: (dir: 1 | -1) => dispatch({ type: "start", dir, order }),
  }
}
