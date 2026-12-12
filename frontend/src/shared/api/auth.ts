import { getJson, postJson, type ApiResult } from './client'
import type { components, paths } from './generated/openapi'

export type OpenApiAuthMe = components['schemas']['AuthMeResponse']
export type AccountUser = components['schemas']['AccountUser']
export type LoginCredentials = components['schemas']['LoginRequest']
export type RegisterCredentials = components['schemas']['RegisterRequest']
export type OpenApiLoginResponse = components['schemas']['LoginResponse']
export type OpenApiRegisterResponse = components['schemas']['RegisterResponse']
export type OpenApiLogoutResponse =
  paths['/api/auth/logout']['post']['responses'][200]['content']['application/json']

export type AuthSession = {
  authenticated: boolean
  login: string
  email: string
  role: AccountUser['role'] | ''
  user?: AccountUser
}

export type LoginResult = {
  success: boolean
  message: string
  user?: AccountUser
}

export type RegisterResult = LoginResult

export type LogoutResult = {
  success: boolean
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function decodeAccountUser(raw: unknown): AccountUser | null {
  if (!isPlainRecord(raw)) return null
  if (
    typeof raw.id !== 'string' ||
    typeof raw.email !== 'string' ||
    (raw.role !== 'user' && raw.role !== 'admin')
  ) return null
  return { id: raw.id, email: raw.email, role: raw.role }
}

export function decodeAuthMe(raw: unknown): AuthSession | null {
  if (!isPlainRecord(raw)) return null
  const candidate = raw as OpenApiAuthMe
  if (typeof candidate.authenticated !== 'boolean') return null
  if (candidate.login !== undefined && typeof candidate.login !== 'string') return null
  if (candidate.email !== undefined && typeof candidate.email !== 'string') return null
  const role = raw.role
  if (role !== undefined && role !== 'user' && role !== 'admin' && !(candidate.authenticated === false && role === '')) return null
  const user = candidate.user === undefined ? undefined : decodeAccountUser(candidate.user)
  if (candidate.user !== undefined && !user) return null
  const email = candidate.email ?? candidate.login ?? user?.email ?? ''
  return {
    authenticated: candidate.authenticated,
    login: candidate.login ?? email,
    email,
    role: role === 'user' || role === 'admin' ? role : user?.role ?? '',
    ...(user ? { user } : {}),
  }
}

function decodeSessionResponse(raw: unknown): LoginResult | null {
  if (!isPlainRecord(raw)) return null
  const candidate = raw as OpenApiLoginResponse
  if (candidate.success !== true) return null
  if (candidate.message !== undefined && typeof candidate.message !== 'string') return null
  const user = candidate.user === undefined ? undefined : decodeAccountUser(candidate.user)
  if (candidate.user !== undefined && !user) return null
  return {
    success: true,
    message: candidate.message ?? 'Авторизация успешна',
    ...(user ? { user } : {}),
  }
}

export function decodeLoginResponse(raw: unknown): LoginResult | null {
  return decodeSessionResponse(raw)
}

export function decodeRegisterResponse(raw: unknown): RegisterResult | null {
  return decodeSessionResponse(raw)
}

export function decodeLogoutResponse(raw: unknown): LogoutResult | null {
  if (!isPlainRecord(raw)) return null
  const candidate = raw as OpenApiLogoutResponse
  if (candidate.success !== true) return null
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
    return postJson<LoginResult>('/api/auth/login', credentials, {
      signal,
      authPolicy: 'public',
      decode: decodeLoginResponse,
    })
  },

  register(credentials: RegisterCredentials, signal?: AbortSignal): Promise<ApiResult<RegisterResult>> {
    return postJson<RegisterResult>('/api/auth/register', credentials, {
      signal,
      authPolicy: 'public',
      decode: decodeRegisterResponse,
    })
  },

  logout(signal?: AbortSignal): Promise<ApiResult<LogoutResult>> {
    return postJson<LogoutResult>('/api/auth/logout', undefined, {
      signal,
      authPolicy: 'public',
      decode: decodeLogoutResponse,
    })
  },
}
