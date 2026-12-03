import { act, cleanup, renderHook } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { ClaudeCheckResult } from "../generated/claudelogin"
import * as toaster from "../ui/toaster"
import { WriteError } from "../useWrite"
import { useClaudeCheck } from "./useClaudeCheck"

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

const stillLocked: ClaudeCheckResult = { result: "still-locked", message: "Still locked." }

function setup() {
  vi.spyOn(toaster, "showToast").mockImplementation(() => {})
  let answer!: (res: ClaudeCheckResult) => void
  let fail!: (err: Error) => void
  const call = vi.fn(
    () =>
      new Promise<ClaudeCheckResult>((resolve, reject) => {
        answer = resolve
        fail = reject
      }),
  )
  const { result } = renderHook(() => useClaudeCheck(call))
  const press = () => act(async () => result.current.check())
  return {
    call,
    hook: result,
    press,
    answer: (res: ClaudeCheckResult) => act(async () => answer(res)),
    fail: (err: Error) => act(async () => fail(err)),
  }
}

test("is pending while the call runs, then holds the result and its message", async () => {
  const { call, hook, press, answer } = setup()
  await press()
  expect(hook.current.pending).toBe(true)
  await press()
  expect(call).toHaveBeenCalledTimes(1)
  await answer(stillLocked)
  expect(hook.current.pending).toBe(false)
  expect(hook.current.result).toEqual(stillLocked)
  expect(hook.current.message).toBe("Still locked.")
})

test("the next press clears the message when it starts", async () => {
  const { hook, press, answer } = setup()
  await press()
  await answer(stillLocked)
  expect(hook.current.message).toBe("Still locked.")
  await press()
  expect(hook.current.message).toBeUndefined()
  expect(hook.current.result).toBeUndefined()
})

test("a request error is the message, until the next press", async () => {
  const { hook, press, fail } = setup()
  await press()
  await fail(new WriteError("Request failed (HTTP 500)."))
  expect(hook.current.message).toBe("Request failed (HTTP 500).")
  expect(hook.current.pending).toBe(false)
  await press()
  expect(hook.current.message).toBeUndefined()
})
