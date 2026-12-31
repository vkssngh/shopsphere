import { Link } from 'react-router'
import { useAuth } from '../auth'
import { useSubmit } from '../useSubmit'

export function Login() {
  const { state, login } = useAuth()
  const notice = state.status === 'anonymous' ? state.notice : undefined
  // After login, OnlyAnonymous moves us away from this page.
  const { error, busy, onSubmit } = useSubmit((form) =>
    login(String(form.get('email')), String(form.get('password'))),
  )

  return (
    <form onSubmit={onSubmit}>
      <h1>Log in</h1>
      {notice && <p role="status">{notice}</p>}
      <label>
        Email
        <input name="email" type="email" autoComplete="email" required />
      </label>
      <label>
        Password
        <input name="password" type="password" autoComplete="current-password" required />
      </label>
      {error && <p role="alert">{error}</p>}
      <button disabled={busy}>{busy ? 'Logging in…' : 'Log in'}</button>
      <p>
        New here? <Link to="/register">Create an account</Link>
      </p>
    </form>
  )
}
