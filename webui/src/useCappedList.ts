import { useRef, useState } from "react"
import type { Connection } from "./connection"
import { useFetched } from "./useFetched"

/**
 * `useFetched` for a list that "Show 50 more" grows. Each query has its own cache entry. `answer` is the last answer of
 * any query, so a page can keep its header while the next query loads.
 */
export function useCappedList<T>(
  key: string,
  query: string,
  defaultLimit: number,
  fetchList: (limit: number, query: string) => Promise<T>,
  rowsOf: (answer: T) => readonly unknown[],
  conn?: Connection,
) {
  // The row count "Show more" asked for; it outlives a refetch that overtakes that request.
  const asked = useRef({ query, rows: 0 })
  const fetched = useFetched(
    key,
    // Runs after render, so `data` is what is on screen, the cached copy included.
    (): Promise<T> => {
      if (asked.current.query !== query) asked.current = { query, rows: 0 }
      return fetchList(Math.max(defaultLimit, asked.current.rows, onScreen()), query)
    },
    conn,
    { id: query },
  )
  const { data, retry } = fetched
  const onScreen = () => (data ? rowsOf(data).length : 0)
  const [answer, setAnswer] = useState(data)
  if (data && data !== answer) setAnswer(data)

  const showMore = () => {
    asked.current = { query, rows: onScreen() + defaultLimit }
    retry()
  }

  return { ...fetched, answer, showMore }
}
