// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, test, vi } from 'vitest'
import { App } from '../../app/App'
import { authApi, getJson } from '../../shared/api'
import { sanitizeReturnTo, useSessionQuery } from './index'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('account registration', () => {
  test('creates a user account with the public email registration endpoint', async () => {
    const fetchMock = vi.fn(async (input: string, init?: RequestInit) => {
      expect(input).toBe('/api/auth/register')
      expect(JSON.parse(String(init?.body))).toEqual({
        email: 'listener@example.test',
        password: 'a-long-enough-password',
      })
      return new Response(JSON.stringify({
        success: true,
        message: 'Аккаунт создан',
        user: { id: 'user-123', email: 'listener@example.test', role: 'user' },
      }), { headers: { 'Content-Type': 'application/json' } })
    })
    vi.stubGlobal('fetch', fetchMock)

    const result = await authApi.register({
      email: 'listener@example.test',
      password: 'a-long-enough-password',
    })

    expect(result.ok).toBe(true)
    if (result.ok) {
      expect(result.data.user?.email).toBe('listener@example.test')
      expect(result.data.user?.role).toBe('user')
    }
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})

describe('sanitizeReturnTo', () => {
  test('allows safe internal SPA paths and strips /app prefix', () => {
    expect(sanitizeReturnTo('/library?path=Artist#track-1')).toBe('/library?path=Artist#track-1')
    expect(sanitizeReturnTo('/app/audit?tab=paths')).toBe('/audit?tab=paths')
    expect(sanitizeReturnTo('/radar')).toBe('/radar')
  })

  test('rejects external URLs, schemes, control chars, dot-segment double slashes, and /account loops', () => {
    expect(sanitizeReturnTo('https://evil.example/steal')).toBe('/downloads')
    expect(sanitizeReturnTo('//evil.example/steal')).toBe('/downloads')
    expect(sanitizeReturnTo('/.//evil.example')).toBe('/downloads')
    expect(sanitizeReturnTo('/downloads/..//evil.example')).toBe('/downloads')
    expect(sanitizeReturnTo('/app//evil.example')).toBe('/downloads')
    expect(sanitizeReturnTo('javascript:alert(1)')).toBe('/downloads')
    expect(sanitizeReturnTo('/\\evil.example')).toBe('/downloads')
    expect(sanitizeReturnTo('/downloads\u0000evil')).toBe('/downloads')
    expect(sanitizeReturnTo('/account')).toBe('/downloads')
    expect(sanitizeReturnTo('/app/account')).toBe('/downloads')
    expect(sanitizeReturnTo('/app/account/')).toBe('/downloads')
    expect(sanitizeReturnTo('')).toBe('/downloads')
    expect(sanitizeReturnTo(null)).toBe('/downloads')
  })
})

describe('auth cancellation and 401 access flow', () => {
  test('aborts in-flight session request when component unmounts', () => {
    let capturedSignal: AbortSignal | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn((_input: string, init?: RequestInit) => {
        capturedSignal = init?.signal ?? undefined
        return new Promise<Response>(() => undefined)
      }),
    )

    function Probe() {
      useSessionQuery()
      return <div>probe</div>
    }

    const queryClient = new QueryClient()
    const view = render(
      <QueryClientProvider client={queryClient}>
        <Probe />
      </QueryClientProvider>,
    )

    expect(capturedSignal).toBeDefined()
    expect(capturedSignal?.aborted).toBe(false)

    view.unmount()
    expect(capturedSignal?.aborted).toBe(true)
  })

  test('keeps the route after protected 401 and returns there after an explicit login', async () => {
    let authenticated = true
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string) => {
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify(
            authenticated
              ? {
                  authenticated: true,
                  email: 'admin@example.test',
                  login: 'admin@example.test',
                  role: 'admin',
                  user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' },
                }
              : { authenticated: false, email: '', login: '' },
          ), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/files') {
          authenticated = false
          return new Response('{"error":"unauthorized"}', {
            status: 401,
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          })
        }
        if (input === '/api/auth/login') {
          authenticated = true
          return new Response('{"success":true,"message":"Авторизация успешна","user":{"id":"admin-test","email":"admin@example.test","role":"admin"}}', {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    const queryClient = new QueryClient()
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/radar']}>
          <App />
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('heading', { name: 'Радар' })).toBeTruthy()

    await act(async () => {
      await getJson('/files')
    })

    expect(await screen.findByText('Для раздела «Радар» требуется вход.')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Радар' })).toBeTruthy()
    fireEvent.click(screen.getByRole('link', { name: 'Перейти ко входу' }))
    expect(await screen.findByRole('heading', { name: 'Аккаунт' })).toBeTruthy()

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'admin@example.test' } })
    fireEvent.change(screen.getByLabelText('Пароль'), { target: { value: 'secret' } })
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Радар' })).toBeTruthy()
    })
  })

  test('shows 401 invalid credentials in the login form and keeps 5xx distinct from sign-out', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string) => {
        if (input === '/api/auth/me') {
          return new Response('{"authenticated":false,"email":"","login":""}', {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/files') {
          return new Response('service unavailable', { status: 503 })
        }
        if (input === '/api/auth/login') {
          return new Response('{"error":"invalid credentials"}', {
            status: 401,
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    const queryClient = new QueryClient()
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/radar']}>
          <App />
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('heading', { name: 'Радар' })).toBeTruthy()

    await act(async () => {
      await getJson('/files')
    })
    // 503 must not replace the current page with a sign-in prompt.
    expect(screen.getByRole('heading', { name: 'Радар' })).toBeTruthy()

    fireEvent.click(await screen.findByRole('link', { name: 'Войти' }))
    expect(await screen.findByRole('heading', { name: 'Аккаунт' })).toBeTruthy()

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'admin@example.test' } })
    fireEvent.change(screen.getByLabelText('Пароль'), { target: { value: 'wrong' } })
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))

    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('Неверный email или пароль')
    })
    expect(screen.getByRole('heading', { name: 'Аккаунт' })).toBeTruthy()
  })

  test('does not cache failed session check as fresh for 30 seconds', async () => {
    let calls = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        calls += 1
        if (calls === 1) {
          return new Response('unavailable', { status: 503 })
        }
        return new Response('{"authenticated":true,"email":"admin@example.test","login":"admin@example.test","role":"admin","user":{"id":"admin-test","email":"admin@example.test","role":"admin"}}', {
          headers: { 'Content-Type': 'application/json' },
        })
      }),
    )

    function SessionProbe() {
      const { data } = useSessionQuery()
      if (!data) return <div>loading</div>
      return <div>{data.ok ? `ok:${data.data.login}` : `err:${data.error.kind}`}</div>
    }

    const queryClient = new QueryClient()
    const first = render(
      <QueryClientProvider client={queryClient}>
        <SessionProbe />
      </QueryClientProvider>,
    )
    expect(await screen.findByText('err:server')).toBeTruthy()
    first.unmount()

    render(
      <QueryClientProvider client={queryClient}>
        <SessionProbe />
      </QueryClientProvider>,
    )
    expect(await screen.findByText('ok:admin@example.test')).toBeTruthy()
    expect(calls).toBe(2)
  })
})

test('logout clears private queries and previous mutation inputs', async () => {
  const client = new QueryClient()
  client.setQueryData(['downloads'], [{ id: 'private' }])
  let signedIn = true
  vi.stubGlobal('fetch', vi.fn(async (path: string) => {
    if (path === '/api/auth/logout') {
      signedIn = false
      return Response.json({ success: true })
    }
    return Response.json(signedIn
      ? { authenticated: true, login: 'user@example.test', email: 'user@example.test', role: 'user' }
      : { authenticated: false, login: '', email: '' })
  }))
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/account']}><App /></MemoryRouter>
    </QueryClientProvider>,
  )
  fireEvent.click(await screen.findByRole('button', { name: 'Выйти' }))
  expect(await screen.findByText('Сессия завершена.')).toBeTruthy()
  expect(client.getQueryData(['downloads'])).toBeUndefined()
  expect(client.getMutationCache().getAll()).toHaveLength(0)
})

describe('account form validation', () => {
  function renderAnonymous(status: number) {
    const fetchMock = vi.fn(async (path: string) => path === '/api/auth/me'
      ? Response.json({ authenticated: false, login: '' })
      : Response.json({ error: 'rejected' }, { status }))
    vi.stubGlobal('fetch', fetchMock)
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/account']}><App /></MemoryRouter>
      </QueryClientProvider>,
    )
    return fetchMock
  }

  test('invalid login and registration input stays local', async () => {
    const requests = renderAnonymous(401)
    const email = await screen.findByLabelText('Email')
    const password = screen.getByLabelText('Пароль')
    fireEvent.change(password, { target: { value: '🎵'.repeat(8) } })
    requests.mockClear()
    for (const value of ['', 'no-at', '@example.org', 'a@', 'a@@b.org', 'a@localhost',
      'two words@x.org', 'a@b .org', 'a..b@x.org', 'a@x..org', 'Name <a@x.org>',
      'a'.repeat(251) + '@x.y', 'я'.repeat(126) + '@x.y']) {
      fireEvent.change(email, { target: { value } })
      fireEvent.click(screen.getByRole('button', { name: 'Войти' }))
      expect(email.getAttribute('aria-invalid')).toBe('true')
    }
    fireEvent.click(screen.getByRole('button', { name: 'Создать аккаунт' }))
    const register = screen.getByRole('button', { name: 'Зарегистрироваться' })
    fireEvent.click(register)
    expect(email.getAttribute('aria-invalid')).toBe('true')
    fireEvent.change(email, { target: { value: 'a@x.org' } })
    for (const length of [7, 73]) {
      fireEvent.change(password, { target: { value: '🎵'.repeat(length) } })
      fireEvent.click(register)
      expect(password.getAttribute('aria-invalid')).toBe('true')
    }
    await act(async () => {})
    expect(requests).not.toHaveBeenCalled()
  })

  test.each([
    [400, 8, 'Проверьте email и пароль'],
    [409, 72, 'Этот email уже зарегистрирован'],
    [429, 8, 'Слишком много попыток'],
  ] as const)('accepts boundary values and shows HTTP %i', async (status, length, message) => {
    const requests = renderAnonymous(status)
    fireEvent.click(await screen.findByRole('button', { name: 'Создать аккаунт' }))
    const email = 'Я'.repeat(125) + '@x.y'
    const password = '🎵'.repeat(length)
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: ' ' + email + ' ' } })
    fireEvent.change(screen.getByLabelText('Пароль'), { target: { value: password } })
    fireEvent.click(screen.getByRole('button', { name: 'Зарегистрироваться' }))
    expect((await screen.findByRole('alert')).textContent).toContain(message)
    expect(requests).toHaveBeenCalledWith('/api/auth/register', expect.objectContaining({
      body: JSON.stringify({ email, password }),
    }))
  })
})
