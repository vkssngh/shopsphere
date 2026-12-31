import { Navigate, Route, Routes } from 'react-router'
import { OnlyAnonymous, RequireAuth } from './auth'
import { Account } from './pages/Account'
import { Login } from './pages/Login'
import { Register } from './pages/Register'

export function App() {
  return (
    <main>
      <Routes>
        <Route element={<OnlyAnonymous />}>
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
        </Route>
        <Route element={<RequireAuth />}>
          <Route path="/account" element={<Account />} />
        </Route>
        <Route path="*" element={<Navigate to="/account" replace />} />
      </Routes>
    </main>
  )
}
