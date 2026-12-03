import { getJson, postJson, type ApiResult } from './client'
import type { components, paths } from './generated/openapi'

export type OpenApiAuthMe = components['schemas']['AuthMeResponse']
export type LoginCredentials = components['schemas']['LoginRequest']
export type OpenApiLoginResponse = components['schemas']['LoginResponse']
export type OpenApiLogoutResponse =
  paths['/logout']['post']['responses'][200]['content']['application/json']

export type AuthSession = {
  authenticated: boolean
  login: string
}

export type LoginResult = {
  success: boolean
  message: string
}

export type LogoutResult = {
  success: boolean
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function decodeAuthMe(raw: unknown): AuthSession | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as OpenApiAuthMe
  if (typeof candidate.authenticated !== 'boolean') {
    return null
  }
  if (candidate.login !== undefined && typeof candidate.login !== 'string') {
    return null
  }
  return {
    authenticated: candidate.authenticated,
    login: candidate.login ?? '',
  }
}

export function decodeLoginResponse(raw: unknown): LoginResult | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as OpenApiLoginResponse
  if (typeof candidate.success !== 'boolean' || !candidate.success) {
    return null
  }
  if (candidate.message !== undefined && typeof candidate.message !== 'string') {
    return null
  }
  return {
    success: candidate.success,
    message: candidate.message ?? 'Авторизация успешна',
  }
}

export function decodeLogoutResponse(raw: unknown): LogoutResult | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as OpenApiLogoutResponse
  if (candidate.success !== true) {
    return null
  }
  return { success: candidate.success }
}

export const authApi = {
  me(signal?: AbortSignal): Promise<ApiResult<AuthSession>> {
    return getJson<AuthSession>('/api/auth/me', {
      signal,
      authPolicy: 'public',
      decode: decodeAuthMe,
    })
  },

  login(credentials: LoginCredentials, signal?: AbortSignal): Promise<ApiResult<LoginResult>> {
    return postJson<LoginResult>('/login', credentials, {
      signal,
      authPolicy: 'public',
      decode: decodeLoginResponse,
    })
  },

  logout(signal?: AbortSignal): Promise<ApiResult<LogoutResult>> {
    return postJson<LogoutResult>('/logout', undefined, {
      signal,
      authPolicy: 'public',
      decode: decodeLogoutResponse,
    })
  },
}
