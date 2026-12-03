// @vitest-environment jsdom
import { readFileSync } from 'node:fs'
import path from 'node:path'
import vm from 'node:vm'
import { afterEach, describe, expect, test, vi } from 'vitest'

type AppStoreShape = {
  user: string | null
  toasts: Array<{ id: number; message: string; type: string }>
  tagEditorHandoffInFlight: boolean
  queue: {
    jobs: unknown[]
    init: () => Promise<void>
    fetchQueue: () => Promise<void>
    scheduleNextPoll: () => void
    openJobInTagEditor: (jobId: string) => Promise<void>
    openAllReadyJobsInTagEditor: () => Promise<void>
  } | null
  init: () => void
  bootstrapSessionAndHandoff: () => Promise<void>
  runPendingTagEditorHandoff: () => Promise<void>
  toast: (message: string, type?: string) => void
  closeLoginModal: () => void
}

type LoginModalInstance = {
  loginUser: string
  password: string
  isLoggingIn: boolean
  error: string | null
  $nextTick: (cb: () => void) => void
  close: () => void
  doLogin: () => Promise<void>
}

function setupLegacyBridgeHarness(options: {
  initialUrl: string
  authenticated?: boolean
  loginOk?: boolean
  invalidateUserOnFetchQueue?: boolean
}) {
  const stores: Record<string, unknown> = {}
  const initHandlers: Array<() => void> = []

  const alpineMock = {
    store(name: string, value?: unknown) {
      if (arguments.length >= 2) {
        stores[name] = value
      }
      return stores[name]
    },
  }

  const queueMock = {
    jobs: [] as unknown[],
    init: vi.fn(async () => {}),
    fetchQueue: vi.fn(async () => {
      if (options.invalidateUserOnFetchQueue) {
        const app = stores.app as AppStoreShape
        app.user = null
      }
    }),
    scheduleNextPoll: vi.fn(),
    openJobInTagEditor: vi.fn(async () => {}),
    openAllReadyJobsInTagEditor: vi.fn(async () => {}),
  }

  window.history.replaceState(null, '', options.initialUrl)

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: vi.fn(() => ({
      matches: true,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  })

  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      disconnect() {}
    },
  )

  const originalAddEventListener = document.addEventListener.bind(document)
  const addListenerSpy = vi
    .spyOn(document, 'addEventListener')
    .mockImplementation(((
      type: string,
      listener: EventListenerOrEventListenerObject,
      opts?: boolean | AddEventListenerOptions,
    ) => {
      if (type === 'alpine:init' && typeof listener === 'function') {
        initHandlers.push(() => listener(new Event('alpine:init')))
        return
      }
      originalAddEventListener(type, listener, opts)
    }) as typeof document.addEventListener)

  const apiMock = {
    auth: {
      me: vi.fn(async () =>
        options.authenticated ? { authenticated: true, login: 'admin' } : { authenticated: false },
      ),
      logout: vi.fn(async () => {}),
    },
    raw: vi.fn(async (url: string) => {
      if (url === '/login') {
        if (options.loginOk === false) {
          return new Response(JSON.stringify({ message: 'Неверный пароль' }), { status: 401 })
        }
        return new Response(JSON.stringify({ ok: true }), { status: 200 })
      }
      return new Response('{}', { status: 200 })
    }),
  }

  Object.assign(window, {
    Alpine: alpineMock,
    api: apiMock,
    createQueueManager: () => queueMock,
  })
  vi.stubGlobal('Alpine', alpineMock)

  const repoRoot = process.cwd().endsWith(`${path.sep}frontend`)
    ? path.resolve(process.cwd(), '..')
    : process.cwd()

  const appStoreCode = readFileSync(
    path.join(repoRoot, 'web', 'static', 'js', 'store', 'app_store.js'),
    'utf8',
  )
  const loginModalCode = readFileSync(
    path.join(repoRoot, 'web', 'static', 'js', 'login_modal.js'),
    'utf8',
  )

  vm.runInThisContext(appStoreCode, { filename: 'app_store.js' })
  vm.runInThisContext(`${loginModalCode}\nglobalThis.__testLoginModalComponent = loginModalComponent;`, {
    filename: 'login_modal.js',
  })

  addListenerSpy.mockRestore()
  for (const handler of initHandlers) {
    handler()
  }

  const appStore = stores.app as AppStoreShape
  const createLoginModal = (
    globalThis as unknown as { __testLoginModalComponent: () => LoginModalInstance }
  ).__testLoginModalComponent
  const loginModal = createLoginModal()
  loginModal.$nextTick = (cb: () => void) => cb()

  return { appStore, loginModal, queueMock, apiMock }
}

describe('legacy tagEditorJob post-login handoff', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    window.history.replaceState(null, '', '/')
  })

  test('preserves ?tagEditorJob= when logged out, then opens selected job once after login', async () => {
    const { appStore, loginModal, queueMock } = setupLegacyBridgeHarness({
      initialUrl: '/?tagEditorJob=job-42',
      authenticated: false,
      loginOk: true,
    })

    appStore.queue = queueMock
    await appStore.bootstrapSessionAndHandoff()

    expect(appStore.user).toBeNull()
    expect(window.location.search).toBe('?tagEditorJob=job-42')
    expect(queueMock.openJobInTagEditor).not.toHaveBeenCalled()
    expect(appStore.toasts.some((t) => t.message.includes('Войдите, чтобы открыть релиз'))).toBe(true)

    loginModal.loginUser = 'admin'
    loginModal.password = 'secret'
    await loginModal.doLogin()

    expect(appStore.user).toBe('admin')
    expect(queueMock.fetchQueue).toHaveBeenCalledTimes(1)
    expect(queueMock.scheduleNextPoll).toHaveBeenCalledTimes(1)
    expect(queueMock.openJobInTagEditor).toHaveBeenCalledTimes(1)
    expect(queueMock.openJobInTagEditor).toHaveBeenCalledWith('job-42')
    expect(window.location.search).toBe('')

    // Subsequent handoff runs must not reopen the job or touch the URL again.
    await appStore.runPendingTagEditorHandoff()
    expect(queueMock.openJobInTagEditor).toHaveBeenCalledTimes(1)
  })

  test('does not execute handoff on failed login or if session becomes unauthenticated during queue sync', async () => {
    const failedHarness = setupLegacyBridgeHarness({
      initialUrl: '/?tagEditorJob=job-99',
      authenticated: false,
      loginOk: false,
    })
    failedHarness.appStore.queue = failedHarness.queueMock
    await failedHarness.appStore.bootstrapSessionAndHandoff()

    failedHarness.loginModal.loginUser = 'admin'
    failedHarness.loginModal.password = 'wrong'
    await failedHarness.loginModal.doLogin()

    expect(failedHarness.loginModal.error).toBe('Неверный пароль')
    expect(failedHarness.appStore.user).toBeNull()
    expect(window.location.search).toBe('?tagEditorJob=job-99')
    expect(failedHarness.queueMock.openJobInTagEditor).not.toHaveBeenCalled()

    const expiredHarness = setupLegacyBridgeHarness({
      initialUrl: '/?tagEditorJob=job-77',
      authenticated: false,
      loginOk: true,
      invalidateUserOnFetchQueue: true,
    })
    expiredHarness.appStore.queue = expiredHarness.queueMock
    await expiredHarness.appStore.bootstrapSessionAndHandoff()

    expiredHarness.loginModal.loginUser = 'admin'
    expiredHarness.loginModal.password = 'secret'
    await expiredHarness.loginModal.doLogin()

    expect(expiredHarness.appStore.user).toBeNull()
    expect(window.location.search).toBe('?tagEditorJob=job-77')
    expect(expiredHarness.queueMock.openJobInTagEditor).not.toHaveBeenCalled()
  })
})
