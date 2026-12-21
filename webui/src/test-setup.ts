import { cleanup, configure } from "@testing-library/react"
import { afterEach } from "vitest"
import { forgetRemembered } from "./agents/useRemembered"
import { describePending, installTimerTracking, type TimerTarget } from "./pendingTimers"
import { runTimerDisposers } from "./timerDisposers"

// findBy and waitFor give up after a second by default, which a machine under load outlasts.
configure({ asyncUtilTimeout: 10_000 })

// jsdom's AbortSignal is not an instance of the AbortSignal that Node's Request checks for, so the
// router's own navigations (a redirect, a click) throw. Dropping the signal only loses cancellation.
const NodeRequest = globalThis.Request

globalThis.Request = class extends NodeRequest {
  constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input, init && { ...init, signal: undefined })
  }
}

// jsdom has no ResizeObserver; Chakra's popper (Menu) observes its anchor with one.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

// jsdom has no object URLs; the composer makes one per uploaded file.
if (typeof URL !== "undefined") {
  URL.createObjectURL ??= () => "blob:test"
  URL.revokeObjectURL ??= () => {}
}

// jsdom has no layout; CodeMirror measures with these.
const emptyRects = () =>
  ({
    length: 0,
    item: () => null,
    [Symbol.iterator]: [][Symbol.iterator],
  }) as unknown as DOMRectList
const zeroRect = () =>
  ({
    x: 0,
    y: 0,
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    width: 0,
    height: 0,
    toJSON() {},
  }) as DOMRect
// Some test files run in the node environment, which has no Range.
if (typeof Range !== "undefined") {
  Range.prototype.getClientRects ??= emptyRects
  Range.prototype.getBoundingClientRect ??= zeroRect
}

const timers = installTimerTracking(
  globalThis as unknown as TimerTarget,
  ...(typeof window === "undefined" ? [] : [window as unknown as TimerTarget]),
)

// A page cache entry, a stored filter or a view pick must never leak into the next test.
afterEach(() => {
  forgetRemembered()
  globalThis.sessionStorage?.clear()
  globalThis.localStorage?.clear()
})

// The explicit cleanup() makes the order against Testing Library's own hook irrelevant: unmounting
// runs the components' timer cleanups before the pending check reads the records.
afterEach(async () => {
  cleanup()
  runTimerDisposers()
  await timers.settle()
  const pending = timers.pending()
  timers.reset()
  if (pending.length > 0) throw new Error(describePending(pending))
})
