import { useCallback, useEffect, useRef, useState } from 'react'

// useLoad runs a request when the screen opens and whenever deps change. An answer that
// arrives after the screen moved on is dropped. Reloading keeps the old data on screen.
export function useLoad(load, deps) {
  const [state, setState] = useState({ loading: true })
  const latest = useRef(0)

  // eslint-disable-next-line react-hooks/exhaustive-deps
  const run = useCallback(async (fresh) => {
    const turn = ++latest.current
    if (fresh) setState({ loading: true })
    try {
      const data = await load()
      if (turn === latest.current) setState({ loading: false, data })
    } catch (error) {
      if (turn === latest.current) setState({ loading: false, error })
    }
  }, deps)

  useEffect(() => {
    run(true)
    return () => {
      latest.current++
    }
  }, [run])

  return { ...state, reload: useCallback(() => run(false), [run]), retry: useCallback(() => run(true), [run]) }
}

// The frame shows the plan on every screen, and a screen that changes it says so.
const PLAN = 'tract:plano'
export const planChanged = () => window.dispatchEvent(new Event(PLAN))
export function useWhenPlanChanges(run) {
  useEffect(() => {
    window.addEventListener(PLAN, run)
    return () => window.removeEventListener(PLAN, run)
  }, [run])
}

// useAction wraps something a button does: one at a time, with its error kept.
export function useAction(action) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const running = useRef(false)

  async function run(...args) {
    if (running.current) return undefined
    running.current = true
    setBusy(true)
    setError(null)
    try {
      return await action(...args)
    } catch (failure) {
      setError(failure)
      return undefined
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return { run, busy, error, clear: () => setError(null) }
}
