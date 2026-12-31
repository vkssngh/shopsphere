import { Link } from 'react-router'
import * as api from '../api'
import { useAuth } from '../auth'
import { useSubmit } from '../useSubmit'

export function Register() {
  const { login } = useAuth()
  const { error, busy, onSubmit } = useSubmit(async (form) => {
    const email = String(form.get('email'))
    const password = String(form.get('password'))
    await api.register(email, password)
    await login(email, password)
  })

  return (
    <form onSubmit={onSubmit}>
      <h1>Create account</h1>
      <label>
        Email
        <input name="email" type="email" autoComplete="email" required />
      </label>
      <label>
        Password (8 to 128 characters)
        <input name="password" type="password" autoComplete="new-password" minLength={8} maxLength={128} required />
      </label>
      {error && <p role="alert">{error}</p>}
      <button disabled={busy}>{busy ? 'Creating…' : 'Create account'}</button>
      <p>
        Already registered? <Link to="/login">Log in</Link>
      </p>
    </form>
  )
}
