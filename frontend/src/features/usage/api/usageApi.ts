import { apiClient } from '@/shared/api/apiClient'
import type {
  TrendPoint,
  UsageBillingResponse,
  UsageDistributionsResponse,
  UsageFilters,
  UsageOptionsResponse,
  UsageObservabilityResponse,
  UsageOverviewResponse,
  UsageRankingsResponse,
  UsageRecordDetail,
  UsageRecordsResponse,
  UsageSummary,
} from '@/shared/types/api'

function filtersToParams(
  filters: UsageFilters,
): Record<string, string | number | boolean | undefined> {
  return {
    scope: filters.scope,
    start: filters.start,
    end: filters.end,
    user_id: filters.user_id,
    user_tag_id: filters.user_tag_id,
    resource_tag_id: filters.resource_tag_id,
    api_key_description: filters.api_key_description,
    model: filters.model,
    source_key: filters.source_key,
    endpoint: filters.endpoint,
    failed: filters.failed,
    request_id: filters.request_id,
  }
}

export function getUsageBilling(filters: UsageFilters): Promise<UsageBillingResponse> {
  return apiClient.get<UsageBillingResponse>('/usage/billing', filtersToParams(filters))
}

export interface RepricingPreview {
  items: {
    username: string
    model: string
    records: number
    cost_usd: number
    deducted_usd: number
    revision: string
  }[]
  skipped: number
  more: boolean
}

export function previewUsageRepricing(filters: UsageFilters) {
  return apiClient.get<RepricingPreview>('/usage/billing/reprice', filtersToParams(filters))
}

export function confirmUsageRepricing(filters: UsageFilters, revisions: string[]) {
  return apiClient.post<void>('/usage/billing/reprice', { revisions }, filtersToParams(filters))
}

export function exportUsageBilling(filters: UsageFilters, language: string): Promise<Blob> {
  return apiClient.getBlob('/usage/billing/export', { ...filtersToParams(filters), lang: language })
}

export function getUsageSummary(filters: UsageFilters): Promise<UsageSummary> {
  return apiClient.get<UsageSummary>('/usage/summary', filtersToParams(filters))
}

export function getUsageTrends(filters: UsageFilters): Promise<TrendPoint[]> {
  return apiClient.get<TrendPoint[]>('/usage/trends', filtersToParams(filters))
}

export function getUsageRankings(
  filters: UsageFilters,
  groupBy: 'api_key_description' | 'model' | 'user',
): Promise<UsageRankingsResponse> {
  return apiClient.get<UsageRankingsResponse>('/usage/rankings', {
    ...filtersToParams(filters),
    group_by: groupBy,
  })
}

export function getUsageDistributions(
  filters: UsageFilters,
): Promise<UsageDistributionsResponse> {
  return apiClient.get<UsageDistributionsResponse>('/usage/distributions', filtersToParams(filters))
}

export function getUsageOverview(
  filters: UsageFilters,
  includeOptions = true,
): Promise<UsageOverviewResponse> {
  return apiClient.get<UsageOverviewResponse>('/usage/overview', {
    ...filtersToParams(filters),
    include_options: includeOptions,
  })
}

export function getUsageObservability(
  filters: UsageFilters,
): Promise<UsageObservabilityResponse> {
  return apiClient.get<UsageObservabilityResponse>(
    '/usage/observability',
    filtersToParams(filters),
  )
}

export function getUsageRecords(
  filters: UsageFilters,
  page: number,
  pageSize: number,
  includeTotal = true,
): Promise<UsageRecordsResponse> {
  return apiClient.get<UsageRecordsResponse>('/usage/records', {
    ...filtersToParams(filters),
    page,
    page_size: pageSize,
    include_total: includeTotal,
  })
}

export function getUsageRecord(
  recordId: number,
  scope?: UsageFilters['scope'],
): Promise<UsageRecordDetail> {
  return apiClient.get<UsageRecordDetail>(`/usage/records/${recordId}`, { scope })
}

type UsageOptionsFilters = Pick<UsageFilters, 'scope' | 'start' | 'end'>

export function getUsageOptions(
  filters: UsageOptionsFilters = {},
): Promise<UsageOptionsResponse> {
  return apiClient.get<UsageOptionsResponse>('/usage/options', {
    scope: filters.scope,
    start: filters.start,
    end: filters.end,
  })
}
