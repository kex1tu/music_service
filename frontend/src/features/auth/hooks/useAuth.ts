import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  authApi,
  type ApiResult,
  type AuthSession,
  type LoginCredentials,
  type LoginResult,
  type LogoutResult,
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

export type LoginMutationInput = LoginCredentials & { signal?: AbortSignal }

export function useLoginMutation() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ signal, ...credentials }: LoginMutationInput): Promise<ApiResult<LoginResult>> => {
      return authApi.login(credentials, signal)
    },
    onSuccess: async (result, credentials) => {
      if (!result.ok) {
        return
      }
      const nextSession: ApiResult<AuthSession> = {
        ok: true,
        data: { authenticated: true, login: credentials.login },
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, nextSession)
      await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
      await queryClient.invalidateQueries({
        predicate: (query) => query.queryKey[0] !== 'auth',
      })
    },
  })
}

export function useLogoutMutation() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (signal?: AbortSignal): Promise<ApiResult<LogoutResult>> => authApi.logout(signal),
    onSuccess: async (result) => {
      if (!result.ok) {
        return
      }
      const clearedSession: ApiResult<AuthSession> = {
        ok: true,
        data: { authenticated: false, login: '' },
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, clearedSession)
      await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== 'auth',
      })
    },
  })
}
