export const DEFAULT_RETURN_TO = '/downloads'

const SCHEME_OR_BACKSLASH = /^[a-zA-Z][a-zA-Z0-9+.-]*:|\\/

function hasControlChars(value: string): boolean {
  for (let index = 0; index < value.length; index += 1) {
    const code = value.charCodeAt(index)
    if (code <= 0x1f || code === 0x7f) {
      return true
    }
  }
  return false
}

function stripAppBasename(pathname: string): string {
  if (pathname === '/app' || pathname === '/app/') {
    return '/'
  }
  if (pathname.startsWith('/app/')) {
    return pathname.slice('/app'.length)
  }
  return pathname
}

export function sanitizeReturnTo(raw: string | null | undefined): string {
  if (typeof raw !== 'string') {
    return DEFAULT_RETURN_TO
  }
  const trimmed = raw.trim()
  if (
    !trimmed ||
    !trimmed.startsWith('/') ||
    trimmed.startsWith('//') ||
    hasControlChars(trimmed) ||
    SCHEME_OR_BACKSLASH.test(trimmed)
  ) {
    return DEFAULT_RETURN_TO
  }

  let parsed: URL
  try {
    parsed = new URL(trimmed, 'http://localhost')
  } catch {
    return DEFAULT_RETURN_TO
  }

  if (parsed.origin !== 'http://localhost' || parsed.pathname.startsWith('//')) {
    return DEFAULT_RETURN_TO
  }

  const pathname = stripAppBasename(parsed.pathname)
  if (
    !pathname ||
    pathname === '/' ||
    pathname.startsWith('//') ||
    pathname === '/account' ||
    pathname.startsWith('/account/')
  ) {
    return DEFAULT_RETURN_TO
  }

  return `${pathname}${parsed.search}${parsed.hash}`
}

export function getReturnToFromLocation(state: unknown, search: string): string {
  if (typeof state === 'object' && state !== null && 'from' in state) {
    const from = (state as { from?: unknown }).from
    if (typeof from === 'string') {
      return sanitizeReturnTo(from)
    }
  }
  const nextParam = new URLSearchParams(search).get('next')
  return sanitizeReturnTo(nextParam)
}

export function isUnauthorizedRedirect(state: unknown, search: string): boolean {
  if (typeof state === 'object' && state !== null && 'reason' in state) {
    if ((state as { reason?: unknown }).reason === 'unauthorized') {
      return true
    }
  }
  return new URLSearchParams(search).get('reason') === 'unauthorized'
}
