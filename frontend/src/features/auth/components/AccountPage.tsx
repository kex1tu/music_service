import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import type { ApiError } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Input } from '../../../shared/ui/Input'
import { useLoginMutation, useLogoutMutation, useRegisterMutation, useSessionQuery } from '../hooks/useAuth'
import { getReturnToFromLocation, isUnauthorizedRedirect } from '../utils/returnTo'

function formatAuthError(error: ApiError, registering: boolean): string {
  if (error.kind === 'unauthorized') {
    return 'Неверный email или пароль'
  }
  if (error.kind === 'http') {
    if (error.status === 409) return 'Этот email уже зарегистрирован. Войдите в аккаунт.'
    if (error.status === 429) return 'Слишком много попыток. Попробуйте позже.'
    if (error.status === 400) {
      return registering
        ? 'Проверьте email и требования к паролю: не менее 12 символов, не более 72 байт.'
        : 'Проверьте email и пароль.'
    }
  }
  return error.message
}

export function AccountPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const sessionQuery = useSessionQuery()
  const loginMutation = useLoginMutation()
  const registerMutation = useRegisterMutation()
  const logoutMutation = useLogoutMutation()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [emailError, setEmailError] = useState<string | undefined>(undefined)
  const [passwordError, setPasswordError] = useState<string | undefined>(undefined)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [logoutError, setLogoutError] = useState<string | null>(null)
  const [signedOutNotice, setSignedOutNotice] = useState(false)
  const [registering, setRegistering] = useState(false)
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

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitError(null)
    setSignedOutNotice(false)

    const trimmedEmail = email.trim()
    const nextEmailError = trimmedEmail && trimmedEmail.includes('@') ? undefined : 'Введите корректный email'
    const passwordLength = Array.from(password).length
    const nextPasswordError = !password
      ? 'Введите пароль'
      : registering && passwordLength < 12
        ? 'Пароль должен содержать не менее 12 символов'
        : undefined
    setEmailError(nextEmailError)
    setPasswordError(nextPasswordError)

    if (nextEmailError || nextPasswordError) return

    const signal = mountControllerRef.current?.signal
    const result = registering
      ? await registerMutation.mutateAsync({ email: trimmedEmail, password, signal })
      : await loginMutation.mutateAsync({ email: trimmedEmail, password, signal })
    if (signal?.aborted) return
    if (!result.ok) {
      if (result.error.kind !== 'aborted') setSubmitError(formatAuthError(result.error, registering))
      return
    }

    setPassword('')
    navigate(returnTo, { replace: true })
  }

  async function handleLogout() {
    setLogoutError(null)
    const signal = mountControllerRef.current?.signal
    const result = await logoutMutation.mutateAsync(signal)
    if (signal?.aborted) return
    if (!result.ok) {
      if (result.error.kind !== 'aborted') setLogoutError(result.error.message)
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
          <p>Регистрация и управление учётной записью Music Manager.</p>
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
          <p>Регистрация и управление учётной записью Music Manager.</p>
        </div>
        <div className="account-card">
          <h2>Не удалось проверить статус сессии</h2>
          <p className="account-alert" role="alert">{reason}</p>
          <div className="account-actions">
            <Button onClick={() => void sessionQuery.refetch()} loading={sessionQuery.isFetching}>Повторить</Button>
          </div>
        </div>
      </section>
    )
  }

  const session = sessionResult.data

  if (session.authenticated) {
    const accountEmail = session.email || session.login
    const roleLabel = session.role === 'admin' ? 'Администратор' : 'Пользователь'
    return (
      <section className="section-page" aria-labelledby="page-title">
        <div className="section-heading">
          <h1 id="page-title">Аккаунт</h1>
          <p>Общая музыкальная библиотека с персональными заданиями загрузчика.</p>
        </div>
        <div className="account-card">
          <div className="account-meta">
            <span className="account-badge">Сессия активна</span>
            <h2>Вы вошли как {accountEmail || 'пользователь'}</h2>
            <p className="account-muted">Роль: {roleLabel}</p>
            <p className="account-muted">Сессия хранится в защищённой cookie браузера.</p>
          </div>
          {logoutError && <p className="account-alert" role="alert">{logoutError}</p>}
          <div className="account-actions">
            <Button variant="danger" onClick={() => void handleLogout()} loading={logoutMutation.isPending}>Выйти</Button>
            <Link className="legacy-link" to={returnTo}>Перейти в раздел</Link>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section className="section-page" aria-labelledby="page-title">
      <div className="section-heading">
        <h1 id="page-title">Аккаунт</h1>
        <p>Войдите или создайте аккаунт, чтобы загружать музыку и работать со staging.</p>
      </div>
      <div className="account-card">
        {redirectedAfter401 && !signedOutNotice && (
          <p className="account-notice" role="status">Требуется авторизация. После входа вы вернётесь к выбранному разделу.</p>
        )}
        {signedOutNotice && <p className="account-notice" role="status">Сессия завершена.</p>}
        <form className="account-form" onSubmit={(event) => void handleSubmit(event)} noValidate>
          <Input
            id="account-email"
            name="email"
            type="email"
            label="Email"
            autoComplete="email"
            value={email}
            error={emailError}
            onChange={(event) => {
              setEmail(event.target.value)
              if (emailError) setEmailError(undefined)
            }}
          />
          <Input
            id="account-password"
            name="password"
            label="Пароль"
            type="password"
            autoComplete={registering ? 'new-password' : 'current-password'}
            minLength={registering ? 12 : undefined}
            maxLength={72}
            value={password}
            error={passwordError}
            onChange={(event) => {
              setPassword(event.target.value)
              if (passwordError) setPasswordError(undefined)
            }}
          />
          {registering && <p className="account-muted">Не менее 12 символов и не более 72 байт. Подтверждение email пока не требуется.</p>}
          {submitError && <p className="account-alert" role="alert">{submitError}</p>}
          <div className="account-actions">
            <Button
              type="submit"
              variant="primary"
              loading={loginMutation.isPending || registerMutation.isPending}
            >
              {registering ? 'Зарегистрироваться' : 'Войти'}
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setRegistering((current) => !current)
                setSubmitError(null)
                setPasswordError(undefined)
              }}
            >
              {registering ? 'Уже есть аккаунт? Войти' : 'Создать аккаунт'}
            </Button>
          </div>
        </form>
      </div>
    </section>
  )
}
