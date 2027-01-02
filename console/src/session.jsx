import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { auth, setCsrfToken, whenSessionEnds } from './api.js'

const SessionContext = createContext(null)
export const useSession = () => useContext(SessionContext)

// status: 'loading', 'error', 'setup', 'out' or 'in'
export function SessionProvider({ children }) {
  const [state, setState] = useState({ status: 'loading' })
  const [server, setServer] = useState({ signupEnabled: false, emailEnabled: false, ssoEnabled: false, preview: false, support: '' })

  const enter = useCallback((session) => {
    setCsrfToken(session.csrf_token)
    setState({ status: 'in', session })
  }, [])

  const leave = useCallback((message) => {
    setCsrfToken('')
    setState({ status: 'out', message })
  }, [])

  const load = useCallback(async () => {
    setState({ status: 'loading' })
    try {
      enter(await auth.me())
    } catch (error) {
      if (error.status !== 401) return setState({ status: 'error', error })
      try {
        const { setup_required: pending, signup_enabled: signupEnabled, email_enabled: emailEnabled, sso_enabled: ssoEnabled, preview = false, support = '' } = await auth.status()
        setServer({ signupEnabled, emailEnabled, ssoEnabled, preview, support })
        setState({ status: pending ? 'setup' : 'out' })
      } catch (failure) {
        setState({ status: 'error', error: failure })
      }
    }
  }, [enter])

  useEffect(() => {
    whenSessionEnds(() => leave('Sua sessão terminou. Entre de novo.'))
    load()
  }, [load, leave])

  const value = useMemo(() => {
    const scopes = state.session?.scopes || []
    return {
      ...state,
      ...server,
      user: state.session?.user,
      hasPassword: !state.session?.sso_only,
      deployment: state.session?.deployment || {},
      can: (scope) => scopes.includes(scope),
      canWrite: scopes.includes('reconciliation:write'),
      isOwner: state.session?.user.role === 'owner',
      enter,
      leave,
      load,
      // Going back and forth between the two forms, while there is still nobody.
      setStatus: (status) => setState({ status, canSetUp: true }),
    }
  }, [state, server, enter, leave, load])

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}
