import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  authApi,
  type ApiResult,
  type AuthSession,
  type LoginCredentials,
  type LoginResult,
  type LogoutResult,
  type RegisterCredentials,
  type RegisterResult,
} from '../../../shared/api'

export const AUTH_QUERY_KEY = ['auth', 'me'] as const

export function useSessionQuery() {
  return useQuery({
    queryKey: AUTH_QUERY_KEY,
    queryFn: ({ signal }) => authApi.me(signal),
    retry: false,
    staleTime: (query) => (query.state.data?.ok ? 30_000 : 0),
  })
}

function authenticatedSession(email: string, user?: LoginResult['user']): AuthSession {
  const resolvedEmail = user?.email ?? email
  return {
    authenticated: true,
    login: resolvedEmail,
    email: resolvedEmail,
    role: user?.role ?? '',
    ...(user ? { user } : {}),
  }
}

async function refreshAfterAuthentication(queryClient: ReturnType<typeof useQueryClient>) {
  await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
  await queryClient.invalidateQueries({
    predicate: (query) => query.queryKey[0] !== 'auth',
  })
}

export type LoginMutationInput = LoginCredentials & { signal?: AbortSignal }

export function useLoginMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ signal, ...credentials }: LoginMutationInput): Promise<ApiResult<LoginResult>> =>
      authApi.login(credentials, signal),
    onSuccess: async (result, credentials) => {
      if (!result.ok) return
      const nextSession: ApiResult<AuthSession> = {
        ok: true,
        data: authenticatedSession(credentials.email, result.data.user),
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, nextSession)
      await refreshAfterAuthentication(queryClient)
    },
  })
}

export type RegisterMutationInput = RegisterCredentials & { signal?: AbortSignal }

export function useRegisterMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ signal, ...credentials }: RegisterMutationInput): Promise<ApiResult<RegisterResult>> =>
      authApi.register(credentials, signal),
    onSuccess: async (result, credentials) => {
      if (!result.ok) return
      const nextSession: ApiResult<AuthSession> = {
        ok: true,
        data: authenticatedSession(credentials.email, result.data.user),
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, nextSession)
      await refreshAfterAuthentication(queryClient)
    },
  })
}

export function useLogoutMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (signal?: AbortSignal): Promise<ApiResult<LogoutResult>> => authApi.logout(signal),
    onSuccess: async (result) => {
      if (!result.ok) return
      const clearedSession: ApiResult<AuthSession> = {
        ok: true,
        data: { authenticated: false, login: '', email: '', role: '' },
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, clearedSession)
      queryClient.getMutationCache().clear()
      await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== 'auth',
      })
    },
  })
}
