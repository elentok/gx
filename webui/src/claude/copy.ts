/** Claude login wording that more than one surface shows. */
export const LOCKED_TITLE = "The keychain on the gx Mac is locked"

export const UNLOCK_INSTRUCTION =
  "On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”."

export const OLD_PASSWORD_HINT = "The keychain may still use an old Mac password."

export const planName = (plan: string) => plan.charAt(0).toUpperCase() + plan.slice(1)
