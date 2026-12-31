import { useEffect, useState } from 'react'
import * as api from '../api'
import { useAuth } from '../auth'
import { useSubmit } from '../useSubmit'

export function Account() {
  const { signedOut } = useAuth()
  const [user, setUser] = useState<api.User | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api
      .request<api.User>('/me', { auth: true })
      .then(setUser)
      .catch((e: Error) => setError(e.message))
  }, [])

  async function end(action: () => Promise<void>, notice: string) {
    try {
      await action()
      signedOut(notice)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Something went wrong')
    }
  }

  const password = useSubmit(async (form) => {
    await api.changePassword(String(form.get('current')), String(form.get('next')))
    signedOut('Password changed. Please log in again.')
  })

  return (
    <>
      <h1>My account</h1>
      {error && <p role="alert">{error}</p>}
      {user ? (
        <p>
          {user.email} ({user.role})
        </p>
      ) : (
        !error && <p>Loading…</p>
      )}
      <button onClick={() => end(api.logout, 'You are logged out.')}>Log out</button>{' '}
      <button onClick={() => end(api.logoutAll, 'Logged out on every device.')}>Log out everywhere</button>

      <form onSubmit={password.onSubmit}>
        <h2>Change password</h2>
        <label>
          Current password
          <input name="current" type="password" autoComplete="current-password" required />
        </label>
        <label>
          New password
          <input name="next" type="password" autoComplete="new-password" minLength={8} maxLength={128} required />
        </label>
        {password.error && <p role="alert">{password.error}</p>}
        <button disabled={password.busy}>Change password</button>
      </form>
    </>
  )
}
