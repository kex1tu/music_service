import React from 'react'
import ReactDOM from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createBrowserRouter, RouterProvider } from 'react-router'
import { App } from './app/App'
import { ConfirmProvider } from './shared/ui/ConfirmProvider'
import './styles.css'

const queryClient = new QueryClient()
const basename = window.location.pathname === '/app' || window.location.pathname.startsWith('/app/') ? '/app' : '/'
const router = createBrowserRouter([{ path: '*', element: <App /> }], { basename })

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <ConfirmProvider>
        <RouterProvider router={router} />
      </ConfirmProvider>
    </QueryClientProvider>
  </React.StrictMode>,
)
