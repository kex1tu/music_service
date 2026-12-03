import React from 'react'
import ReactDOM from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Link, Route, Routes } from 'react-router'
import './styles.css'

const queryClient = new QueryClient()

function Foundation() {
  return (
    <main className="mx-auto min-h-screen max-w-3xl p-6 text-zinc-100">
      <h1 className="text-2xl font-semibold">Music Manager</h1>
      <p className="mt-3 text-zinc-300">Новый интерфейс готовится к переносу разделов.</p>
      <Link className="mt-6 inline-block underline" to="example">Проверить вложенный маршрут</Link>
    </main>
  )
}

function Example() {
  return <main className="p-6 text-zinc-100"><h1>Вложенный маршрут</h1><Link to="/">На главную</Link></main>
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter basename="/app">
        <Routes>
          <Route path="/" element={<Foundation />} />
          <Route path="/example" element={<Example />} />
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
)
