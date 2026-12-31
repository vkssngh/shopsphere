import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { Navigate, Outlet, useLocation } from 'react-router'
import * as api from './api'

// A union type: the state is always exactly one of these three.
type AuthState =
  | { status: 'loading' }
  // notice: why the user just left, shown on the login page.
  | { status: 'anonymous'; notice?: string }
  | { status: 'authenticated'; user: api.User }

interface AuthContextValue {
  state: AuthState
  login: (email: string, password: string) => Promise<void>
  /** Forget the user in this tab, after a logout. */
  signedOut: (notice?: string) => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({ status: 'loading' })
  const signedOut = (notice?: string) => setState({ status: 'anonymous', notice })

  // On page load there is no access token. The cookie may get us one.
  useEffect(() => {
    api.onSessionLost(() => signedOut())
    api
      .refreshSession()
      .then((session) => setState({ status: 'authenticated', user: session.user }))
      .catch(() => signedOut())
  }, [])

  async function login(email: string, password: string) {
    const user = await api.login(email, password)
    setState({ status: 'authenticated', user })
  }

  return <AuthContext.Provider value={{ state, login, signedOut }}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const value = useContext(AuthContext)
  if (!value) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return value
}

/** Routes inside this one are only for logged-in users. */
export function RequireAuth() {
  const { state } = useAuth()
  const location = useLocation()

  if (state.status === 'loading') return <p>Loading…</p>
  if (state.status === 'anonymous') {
    // Remember where the user wanted to go, unless they logged out on purpose.
    return <Navigate to="/login" replace state={state.notice ? null : { from: location.pathname }} />
  }
  return <Outlet />
}

/** Login and register are pointless for someone already logged in. */
export function OnlyAnonymous() {
  const { state } = useAuth()
  const from = (useLocation().state as { from?: string } | null)?.from

  if (state.status === 'loading') return <p>Loading…</p>
  if (state.status === 'authenticated') return <Navigate to={from ?? '/account'} replace />
  return <Outlet />
}
