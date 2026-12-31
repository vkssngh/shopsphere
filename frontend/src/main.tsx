import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { ApiError } from './api'
import { App } from './App'
import { AuthProvider } from './auth'
import './styles.css'

// One cache for data from the API.
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000, // for 30 s, cached data is used without asking again
      // A 404 or 400 stays the same however often it is asked.
      retry: (failures, error) => failures < 2 && !(error instanceof ApiError && error.status < 500),
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AuthProvider>
          <App />
        </AuthProvider>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
