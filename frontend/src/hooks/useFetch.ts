import { useCallback, useEffect, useState } from 'react'

export interface FetchState<T> {
  data: T | undefined
  error: unknown
  loading: boolean
  reload: () => void
  setData: (updater: (prev: T | undefined) => T | undefined) => void
}

interface Result<T> {
  key: string | null
  data?: T
  error?: unknown
}

/**
 * Runs `fetcher` whenever `deps` change and tracks loading/error state.
 *
 * `loading` is derived (the latest settled result belongs to an older
 * request key), so no state is set synchronously inside the effect. Results
 * of superseded requests are ignored to avoid races, and the previous data
 * stays visible while a new request is in flight.
 *
 * `deps` must be JSON-serialisable primitives (ids, page numbers, filters).
 */
export function useFetch<T>(fetcher: () => Promise<T>, deps: ReadonlyArray<string | number | boolean | undefined | null>): FetchState<T> {
  const [tick, setTick] = useState(0)
  const [result, setResult] = useState<Result<T>>({ key: null })

  // Each distinct (deps, tick) combination identifies one request.
  const key = JSON.stringify([...deps, tick])

  useEffect(() => {
    let active = true
    fetcher().then(
      (data) => active && setResult({ key, data }),
      (error) => active && setResult((prev) => ({ key, data: prev.data, error })),
    )
    return () => {
      active = false
    }
    // `fetcher` is intentionally captured from the render that produced `key`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])

  const loading = result.key !== key
  const reload = useCallback(() => setTick((t) => t + 1), [])
  const setData = useCallback(
    (u: (prev: T | undefined) => T | undefined) => setResult((r) => ({ ...r, data: u(r.data) })),
    [],
  )
  return { data: result.data, error: loading ? undefined : result.error, loading, reload, setData }
}
