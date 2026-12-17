// NormalizeEmail uses net/mail, requires a bare address with a dotted domain
// and measures the lowercased value in UTF-8 bytes, not UTF-16 code units.
function dotAtom(part: string): boolean {
  return part.split('.').every((atom) => atom.length > 0 && !/[\s\p{Cc}()<>[\]:;@\\,"]/u.test(atom))
}

function ipv4Literal(domain: string): boolean {
  if (!/^\[\d+(?:\.\d+){3}\]$/.test(domain)) return false
  return domain.slice(1, -1).split('.').every((part) => String(Number(part)) === part && Number(part) <= 255)
}

export function emailValidationError(email: string): string | undefined {
  if (!email) return 'Введите email'
  if (new TextEncoder().encode(email.toLowerCase()).length > 254) {
    return 'Email слишком длинный (максимум 254 байта)'
  }
  const [local, domain, extra] = email.split('@')
  if (!local || !domain || extra !== undefined || !dotAtom(local) ||
      !domain.includes('.') || !(dotAtom(domain) || ipv4Literal(domain))) {
    return 'Введите корректный email'
  }
}
