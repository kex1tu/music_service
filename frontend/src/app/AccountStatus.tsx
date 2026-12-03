import { CircleHelp, UserRound } from 'lucide-react'
import { Link, useLocation } from 'react-router'
import { sanitizeReturnTo, useSessionQuery } from '../features/auth'

export function AccountStatus() {
  const { pathname, search, hash } = useLocation()
  const normalizedPath = pathname.replace(/\/+$/, '') || '/'
  const { data, isPending } = useSessionQuery()
  const session = data?.ok ? data.data : null

  if (isPending || !session) {
    return (
      <span
        className="account-unknown"
        role="status"
        aria-label={isPending ? 'Проверка аккаунта' : 'Статус аккаунта недоступен'}
      >
        <CircleHelp aria-hidden="true" size={18} />
      </span>
    )
  }

  const linkState =
    normalizedPath !== '/account'
      ? { from: sanitizeReturnTo(`${pathname}${search}${hash}`) }
      : undefined

  if (session.authenticated) {
    return (
      <Link
        className="account-icon"
        to="/account"
        state={linkState}
        aria-label={session.login ? `Аккаунт: ${session.login}` : 'Аккаунт'}
      >
        <UserRound aria-hidden="true" size={18} />
      </Link>
    )
  }

  return (
    <Link className="account-sign-in" to="/account" state={linkState}>
      Войти
    </Link>
  )
}
