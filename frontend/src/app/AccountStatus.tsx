import { useQuery } from '@tanstack/react-query'
import { CircleHelp, UserRound } from 'lucide-react'
import { Link } from 'react-router'
import { getJson } from '../shared/api/client'

type Session = { authenticated: boolean; login?: string }

export function AccountStatus() {
  const { data, isPending } = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: ({ signal }) => getJson<Session>('/api/auth/me', signal),
    retry: false,
    staleTime: 30_000,
  })
  const session = data?.ok ? data.data : null

  if (isPending || !session || typeof session !== 'object' || typeof session.authenticated !== 'boolean') {
    return <span className="account-unknown" role="status" aria-label={isPending ? 'Проверка аккаунта' : 'Статус аккаунта недоступен'}><CircleHelp aria-hidden="true" size={18} /></span>
  }

  if (session.authenticated) {
    return <Link className="account-icon" to="/account" aria-label={typeof session.login === 'string' && session.login ? `Аккаунт: ${session.login}` : 'Аккаунт'}><UserRound aria-hidden="true" size={18} /></Link>
  }

  return <Link className="account-sign-in" to="/account">Войти</Link>
}
