import { apiClient } from '@/shared/api/apiClient'

export type ProxyServer = { id: number; name: string; url: string }

export async function listProxies() {
  return (await apiClient.get<{ items: ProxyServer[] }>('/proxies')).items
}

export function proxyLabel(raw: string) {
  try {
    const url = new URL(raw)
    return `${url.protocol}//${url.username ? `${url.username}@` : ''}${url.host}`
  } catch {
    return '—'
  }
}
