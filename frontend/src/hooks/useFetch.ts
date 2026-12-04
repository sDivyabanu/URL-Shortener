import { useCallback, useEffect, useRef, useState, type DependencyList } from 'react'

export interface FetchState<T> {
  data: T | undefined
  error: unknown
  loading: boolean
  reload: () => void
  setData: (updater: (prev: T | undefined) => T | undefined) => void
}

/**
 * Runs `fetcher` whenever `deps` change and tracks loading/error state.
 * Responses from superseded requests are ignored to avoid race conditions.
 */
export function useFetch<T>(fetcher: () => Promise<T>, deps: DependencyList): FetchState<T> {
  const [data, setDataState] = useState<T>()
  const [error, setError] = useState<unknown>()
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)
  const fetcherRef = useRef(fetcher)
  fetcherRef.current = fetcher

  useEffect(() => {
    let active = true
    setLoading(true)
    setError(undefined)
    fetcherRef
      .current()
      .then((d) => active && setDataState(d))
      .catch((e) => active && setError(e))
      .finally(() => active && setLoading(false))
    return () => {
      active = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  const reload = useCallback(() => setTick((t) => t + 1), [])
  const setData = useCallback((u: (prev: T | undefined) => T | undefined) => setDataState(u), [])
  return { data, error, loading, reload, setData }
}
