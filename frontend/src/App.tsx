import { Navigate, Route, Routes } from 'react-router'
import { OnlyAnonymous, RequireAuth } from './auth'
import { Layout } from './Layout'
import { Account } from './pages/Account'
import { Login } from './pages/Login'
import { Products } from './pages/Products'
import { ProductView } from './pages/ProductView'
import { Register } from './pages/Register'

export function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        {/* Browsing needs no login. */}
        <Route path="/products" element={<Products />} />
        <Route path="/products/:slug" element={<ProductView />} />
        <Route element={<OnlyAnonymous />}>
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
        </Route>
        <Route element={<RequireAuth />}>
          <Route path="/account" element={<Account />} />
        </Route>
        <Route path="*" element={<Navigate to="/products" replace />} />
      </Route>
    </Routes>
  )
}
