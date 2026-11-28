import type { Sent } from "./answer"
import { createKeyedStore } from "./keyedStore"

// The send outcome per ticket. It outlives the page that sent it: the answer page goes back to the
// ticket page.
const sents = createKeyedStore<Sent>()

export const recordSent = (address: string, sent: Sent) => sents.set(address, sent)

export const useSent = (address: string): Sent | null => sents.useValue(address) ?? null

/** For tests: forget every recorded send. */
export const clearSents = () => sents.clear()
