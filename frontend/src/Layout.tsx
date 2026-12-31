import { Link, Outlet } from 'react-router'
import { useAuth } from './auth'

/** The frame around every page. <Outlet> is where the page goes. */
export function Layout() {
  const { state } = useAuth()
  return (
    <>
      <header>
        <Link to="/products">ShopSphere</Link>
        {state.status === 'authenticated' && <Link to="/account">My account</Link>}
        {state.status === 'anonymous' && <Link to="/login">Log in</Link>}
      </header>
      <main>
        <Outlet />
      </main>
    </>
  )
}
