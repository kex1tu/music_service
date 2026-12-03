export type ApiTransport = (input: string, init: RequestInit) => Promise<Response>

export const fetchTransport: ApiTransport = (input, init) => {
  return fetch(input, { ...init, credentials: 'same-origin' })
}
