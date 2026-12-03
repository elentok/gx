import { createOpenStore } from "../shell/externalStore"

// App-level, so every caller opens the one dialog that SignInHost draws.
const store = createOpenStore()

export const openClaudeSignIn = () => store.set(true)
export const closeClaudeSignIn = () => store.set(false)
export const useClaudeSignInOpen = store.use
