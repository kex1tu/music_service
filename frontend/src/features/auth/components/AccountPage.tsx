import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import type { ApiError } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Input } from '../../../shared/ui/Input'
import { useLoginMutation, useLogoutMutation, useSessionQuery } from '../hooks/useAuth'
import { getReturnToFromLocation, isUnauthorizedRedirect } from '../utils/returnTo'

function formatLoginError(error: ApiError): string {
  if (error.kind === 'unauthorized') {
    if (error.message === 'invalid credentials' || error.message === 'unauthorized') {
      return 'Неверный логин или пароль'
    }
    return error.message
  }
  if (error.kind === 'http' && error.status === 400) {
    return error.message === 'invalid json' ? 'Некорректные данные формы входа' : error.message
  }
  return error.message
}

export function AccountPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const sessionQuery = useSessionQuery()
  const loginMutation = useLoginMutation()
  const logoutMutation = useLogoutMutation()

  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [loginError, setLoginError] = useState<string | undefined>(undefined)
  const [passwordError, setPasswordError] = useState<string | undefined>(undefined)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [logoutError, setLogoutError] = useState<string | null>(null)
  const [signedOutNotice, setSignedOutNotice] = useState(false)
  const mountControllerRef = useRef<AbortController | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    mountControllerRef.current = controller
    return () => {
      controller.abort()
      mountControllerRef.current = null
    }
  }, [])

  const returnTo = getReturnToFromLocation(location.state, location.search)
  const redirectedAfter401 = isUnauthorizedRedirect(location.state, location.search)

  async function handleLoginSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitError(null)
    setSignedOutNotice(false)

    const trimmedLogin = login.trim()
    const nextLoginError = trimmedLogin ? undefined : 'Введите логин'
    const nextPasswordError = password ? undefined : 'Введите пароль'
    setLoginError(nextLoginError)
    setPasswordError(nextPasswordError)

    if (nextLoginError || nextPasswordError) {
      return
    }

    const signal = mountControllerRef.current?.signal
    const result = await loginMutation.mutateAsync({ login: trimmedLogin, password, signal })
    if (signal?.aborted) {
      return
    }
    if (!result.ok) {
      if (result.error.kind !== 'aborted') {
        setSubmitError(formatLoginError(result.error))
      }
      return
    }

    setPassword('')
    navigate(returnTo, { replace: true })
  }

  async function handleLogout() {
    setLogoutError(null)
    const signal = mountControllerRef.current?.signal
    const result = await logoutMutation.mutateAsync(signal)
    if (signal?.aborted) {
      return
    }
    if (!result.ok) {
      if (result.error.kind !== 'aborted') {
        setLogoutError(result.error.message)
      }
      return
    }
    setSignedOutNotice(true)
  }

  const sessionResult = sessionQuery.data

  if (sessionQuery.isPending) {
    return (
      <section className="section-page" aria-labelledby="page-title">
        <div className="section-heading">
          <h1 id="page-title">Аккаунт</h1>
          <p>Управление текущей сессией администратора.</p>
        </div>
        <div className="account-card" role="status">
          <h2>Проверяем сессию</h2>
          <p className="account-muted">Ожидаем ответ от сервера авторизации…</p>
        </div>
      </section>
    )
  }

  if (!sessionResult || !sessionResult.ok) {
    const reason = sessionResult && !sessionResult.ok ? sessionResult.error.message : 'Сервер недоступен'
    return (
      <section className="section-page" aria-labelledby="page-title">
        <div className="section-heading">
          <h1 id="page-title">Аккаунт</h1>
          <p>Управление текущей сессией администратора.</p>
        </div>
        <div className="account-card">
          <h2>Не удалось проверить статус сессии</h2>
          <p className="account-alert" role="alert">
            {reason}
          </p>
          <div className="account-actions">
            <Button onClick={() => void sessionQuery.refetch()} loading={sessionQuery.isFetching}>
              Повторить
            </Button>
          </div>
        </div>
      </section>
    )
  }

  const session = sessionResult.data

  if (session.authenticated) {
    return (
      <section className="section-page" aria-labelledby="page-title">
        <div className="section-heading">
          <h1 id="page-title">Аккаунт</h1>
          <p>Управление текущей сессией администратора.</p>
        </div>
        <div className="account-card">
          <div className="account-meta">
            <span className="account-badge">Сессия активна</span>
            <h2>Вы вошли как {session.login || 'администратор'}</h2>
            <p className="account-muted">
              Сессия сохраняется в защищённой cookie браузера для запросов на этом сервере.
            </p>
          </div>
          {logoutError && (
            <p className="account-alert" role="alert">
              {logoutError}
            </p>
          )}
          <div className="account-actions">
            <Button
              variant="danger"
              onClick={() => void handleLogout()}
              loading={logoutMutation.isPending}
            >
              Выйти
            </Button>
            <Link className="legacy-link" to={returnTo}>
              Перейти в раздел
            </Link>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section className="section-page" aria-labelledby="page-title">
      <div className="section-heading">
        <h1 id="page-title">Аккаунт</h1>
        <p>Войдите под учётной записью администратора для доступа к защищённым разделам.</p>
      </div>
      <div className="account-card">
        {redirectedAfter401 && !signedOutNotice && (
          <p className="account-notice" role="status">
            Требуется авторизация. После входа вы вернётесь к выбранному разделу.
          </p>
        )}
        {signedOutNotice && (
          <p className="account-notice" role="status">
            Сессия завершена.
          </p>
        )}
        <form className="account-form" onSubmit={(event) => void handleLoginSubmit(event)} noValidate>
          <Input
            id="account-login"
            name="login"
            label="Логин"
            autoComplete="username"
            value={login}
            error={loginError}
            onChange={(event) => {
              setLogin(event.target.value)
              if (loginError) {
                setLoginError(undefined)
              }
            }}
          />
          <Input
            id="account-password"
            name="password"
            label="Пароль"
            type="password"
            autoComplete="current-password"
            value={password}
            error={passwordError}
            onChange={(event) => {
              setPassword(event.target.value)
              if (passwordError) {
                setPasswordError(undefined)
              }
            }}
          />
          {submitError && (
            <p className="account-alert" role="alert">
              {submitError}
            </p>
          )}
          <div className="account-actions">
            <Button type="submit" variant="primary" loading={loginMutation.isPending}>
              Войти
            </Button>
          </div>
        </form>
      </div>
    </section>
  )
}
