import { apiClient } from '@/shared/api/apiClient'
import type { HealthStatusBucket } from '@/shared/types/api'

export const upstreamSectionNames = [
  'gemini-api-key',
  'interactions-api-key',
  'codex-api-key',
  'xai-api-key',
  'meta-api-key',
  'claude-api-key',
  'vertex-api-key',
  'openai-compatibility',
] as const

export type UpstreamSection = (typeof upstreamSectionNames)[number]
export type UpstreamItem = Record<string, unknown>

export function validUpstreamWeight(weight: number | null): boolean {
  return weight === null || (Number.isSafeInteger(weight) && weight <= 1_000_000)
}

export interface DiscoveredUpstreamModel {
  name: string
  alias?: string
  display_name?: string
}

export interface DiscoverUpstreamModelsRequest {
  section: UpstreamSection
  base_url: string
  api_key?: string
  auth_index?: string
  headers?: Record<string, string>
}

export interface UpstreamUsageTrendPoint {
  bucket: string
  records: number
  failed_records: number
  total_tokens: number
  base_cost_usd: number
}

export interface UpstreamUsageModel {
  model: string
  records: number
  total_tokens: number
  base_cost_usd: number
  unpriced_records: number
}

export interface UpstreamUsageRow {
  source_key?: string
  source_keys?: string[]
  records: number
  failed_records: number
  input_tokens: number
  uncached_input_tokens?: number
  output_tokens: number
  cached_tokens: number
  reasoning_tokens: number
  total_tokens: number
  cache_hit_rate?: number
  success_rate?: number
  average_tokens_per_request?: number
  base_cost_usd: number
  unpriced_records: number
  ambiguous: boolean
  trends: UpstreamUsageTrendPoint[]
  models: UpstreamUsageModel[]
}

export interface UpstreamUsageResponse {
  revision: string
  start: string
  end: string
  partial: boolean
  sections: Partial<Record<UpstreamSection, UpstreamUsageRow[]>>
}

interface UpstreamSectionsResponse {
  sections: Partial<Record<UpstreamSection, UpstreamItem[]>>
  api_version?: number
  revision?: string
  usage_source_keys?: Partial<Record<UpstreamSection, string[][]>>
  recent_requests?: Partial<Record<UpstreamSection, HealthStatusBucket[][]>>
}

export async function listUpstreamSections() {
  const response = await apiClient.get<UpstreamSectionsResponse>('/upstreams')
  const sections = Object.fromEntries(
    upstreamSectionNames.map((name) => [name, Array.isArray(response.sections[name]) ? response.sections[name] : []]),
  ) as Record<UpstreamSection, UpstreamItem[]>
  return {
    sections,
    apiVersion: response.api_version ?? 0,
    revision: response.revision ?? '',
    usageSourceKeys: response.usage_source_keys ?? {},
    recentRequests: response.recent_requests ?? {},
  }
}

export interface UpstreamAnnotation {
  display_name: string
  remark: string
}

export function updateUpstreamAnnotation(
  section: UpstreamSection, index: number, revision: string,
  previous: UpstreamAnnotation, value: UpstreamAnnotation,
) {
  return apiClient.patch<UpstreamAnnotation>(`/upstreams/${section}`, { index, revision, previous, value })
}

export function replaceUpstreamSection(section: UpstreamSection, items: UpstreamItem[], apiVersion = 0, revision = '') {
  return apiClient.put<void>(`/upstreams/${section}`, apiVersion === 8 ? { items, api_version: apiVersion, revision } : items)
}

export async function discoverUpstreamModels(payload: DiscoverUpstreamModelsRequest): Promise<DiscoveredUpstreamModel[]> {
  const response = await apiClient.post<{ models: DiscoveredUpstreamModel[] }>('/upstreams/models', payload)
  return Array.isArray(response.models) ? response.models : []
}

export function getUpstreamUsage(start: string, end: string): Promise<UpstreamUsageResponse> {
  return apiClient.get<UpstreamUsageResponse>('/upstreams/usage', { start, end })
}
