import { apiClient } from '@/shared/api/apiClient'

export interface ProxyAssociatedResource {
  name: string
  detail: string
}

export type ProxyServer = {
  id: number
  name: string
  url: string
  created_at?: string
  accounts?: ProxyAssociatedResource[]
  upstreams?: ProxyAssociatedResource[]
}

export interface ProxyLatencyResult {
  latency_ms: number
  target: string
}

export type ProxyProtocol = 'http' | 'https' | 'socks5' | 'socks5h'

export interface ParsedProxyURL {
  protocol: ProxyProtocol
  host: string
  port: string
  username: string
  password: string
  hasAuth: boolean
}

export async function listProxies() {
  const response = await apiClient.get<{ items: ProxyServer[] }>('/proxies')
  return Array.isArray(response.items) ? response.items : []
}

export function testSavedProxy(id: number) {
  return apiClient.post<ProxyLatencyResult>(`/proxies/${id}/test`)
}

export function testProxyURL(url: string) {
  return apiClient.post<ProxyLatencyResult>('/proxies/test', { url })
}

export function proxyLabel(raw: string) {
  try {
    const url = new URL(raw)
    return `${url.protocol}//${url.username ? `${url.username}@` : ''}${url.host}`
  } catch {
    return '—'
  }
}

export function proxyProtocol(raw: string): ProxyProtocol | '' {
  try {
    const protocol = new URL(raw).protocol.replace(':', '').toLowerCase()
    return ['http', 'https', 'socks5', 'socks5h'].includes(protocol) ? protocol as ProxyProtocol : ''
  } catch {
    return ''
  }
}

export function proxyProtocolLabel(raw: string): string {
  const protocol = proxyProtocol(raw)
  return protocol ? protocol.toUpperCase() : '—'
}

export function proxyAddress(raw: string): string {
  try {
    return new URL(raw).host || '—'
  } catch {
    return '—'
  }
}

export function parseProxyURL(raw: string): ParsedProxyURL {
  try {
    const url = new URL(raw)
    const protocol = url.protocol.replace(':', '').toLowerCase()
    const normalizedProtocol = ['http', 'https', 'socks5', 'socks5h'].includes(protocol)
      ? protocol as ProxyProtocol
      : 'http'
    return {
      protocol: normalizedProtocol,
      host: url.hostname.replace(/^\[|\]$/g, ''),
      port: url.port || (normalizedProtocol === 'http' ? '80' : normalizedProtocol === 'https' ? '443' : '1080'),
      username: decodeURIComponent(url.username),
      password: decodeURIComponent(url.password),
      hasAuth: Boolean(url.username || url.password),
    }
  } catch {
    return { protocol: 'socks5', host: '', port: '1080', username: '', password: '', hasAuth: false }
  }
}

export function composeProxyURL(parsed: ParsedProxyURL): string {
  const host = parsed.host.trim().replace(/^\[|\]$/g, '')
  if (!host) return ''
  const authorityHost = host.includes(':') ? `[${host}]` : host
  const port = parsed.port.trim()
  const username = parsed.username.trim()
  const password = parsed.password
  const auth = username || password
    ? `${encodeURIComponent(username)}${password ? `:${encodeURIComponent(password)}` : ''}@`
    : ''
  return `${parsed.protocol}://${auth}${authorityHost}${port ? `:${port}` : ''}`
}
