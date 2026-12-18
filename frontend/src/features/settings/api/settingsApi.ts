import { apiClient } from '@/shared/api/apiClient'
import type {
  BrandingResponse,
  CollectorStatus,
  CPAMCConfigResponse,
  SettingsResponse,
  SettingsUpdatePayload,
  UserDefaultsResponse,
} from '@/shared/types/api'

export interface CPAConfigResponse {
  content: string
  api_version?: number
  revision?: string
}

export interface CPAFlowControlWindow {
  requests: number
  'period-ms': number
  [key: string]: unknown
}

export interface CPAFlowControlRule {
  id: string
  label?: string
  stage: 'request' | 'attempt' | string
  scope?: string
  'group-by'?: string[]
  key?: string
  model?: string
  provider?: string
  account?: string
  credential?: string
  'auth-kind'?: string
  keys?: string[]
  models?: string[]
  accounts?: string[]
  'max-concurrent'?: number
  windows?: CPAFlowControlWindow[]
  [key: string]: unknown
}

export interface CPAFlowControlObservation {
  realtime?: boolean
  resources?: boolean
  'interval-ms'?: number
  'max-observers'?: number
  [key: string]: unknown
}

export interface CPAFlowControlQueue {
  'max-waiting'?: number
  'max-waiting-per-key'?: number
  'max-bytes'?: number
  'max-wait-ms'?: number
  [key: string]: unknown
}

export interface CPAFlowControlPolicy {
  version?: number
  enabled?: boolean
  observation?: CPAFlowControlObservation
  queue?: CPAFlowControlQueue
  'max-buckets'?: number
  'max-history'?: number
  rules?: CPAFlowControlRule[]
  [key: string]: unknown
}

export interface CPAFlowControlReference {
  ref: string
  label: string
  provider?: string
  account?: string
  'auth-kind'?: string
  'auth-ids'?: string[]
}

export interface CPAFlowControlModelOption {
  ref: string
  provider: string
  model: string
  aliases?: string[]
  accounts?: string[]
}

export interface CPAFlowControlFailure {
  code?: string
  rule?: string
  message?: string
  'rejected-at'?: string
}

export interface CPAFlowControlStatus {
  'schema-version'?: number
  supported?: boolean
  unavailable?: boolean
  'write-supported'?: boolean
  policy_revision?: string
  'configuration-error'?: boolean
  'configuration-failure'?: CPAFlowControlFailure | null
  'configured-enabled'?: boolean
  'configured-policy'?: CPAFlowControlPolicy
  policy?: CPAFlowControlPolicy
  state?: Record<string, unknown>
  keys?: CPAFlowControlReference[]
  accounts?: CPAFlowControlReference[]
  models?: string[]
  'model-options'?: CPAFlowControlModelOption[]
  'model-options-truncated'?: boolean
  features?: string[]
  'legacy-policy'?: boolean
  [key: string]: unknown
}

export interface CPAFlowControlMigrationPreview {
  config?: CPAFlowControlPolicy
  issues?: Array<{ rule?: string; reason: string }>
  ready?: boolean
  source?: string
}

export interface CPAFlowControlUpdatePayload {
  policy: CPAFlowControlPolicy
  revision: string
}

export function getBranding(): Promise<BrandingResponse> {
  return apiClient.get<BrandingResponse>('/branding')
}

export function getSettings(): Promise<SettingsResponse> {
  return apiClient.get<SettingsResponse>('/settings')
}

export function getUserDefaults(): Promise<UserDefaultsResponse> {
  return apiClient.get<UserDefaultsResponse>('/settings/user-defaults')
}

export function getCPAMCConfig(): Promise<CPAMCConfigResponse> {
  return apiClient.get<CPAMCConfigResponse>('/cpamc/config')
}

export function updateSettings(payload: SettingsUpdatePayload): Promise<SettingsResponse> {
  return apiClient.put<SettingsResponse>('/settings', payload)
}

export function getCollectorStatus(): Promise<CollectorStatus> {
  return apiClient.get<CollectorStatus>('/collector/status')
}

export function getCPAConfig(): Promise<CPAConfigResponse> {
  return apiClient.get<CPAConfigResponse>('/settings/cpa-config')
}

export function updateCPAConfig(payload: CPAConfigResponse): Promise<CPAConfigResponse> {
  return apiClient.put<CPAConfigResponse>('/settings/cpa-config', payload)
}

export function getCPAFlowControl(): Promise<CPAFlowControlStatus> {
  return apiClient.get<CPAFlowControlStatus>('/settings/cpa-flow-control')
}

export function updateCPAFlowControl(payload: CPAFlowControlUpdatePayload): Promise<{ saved: boolean }> {
  return apiClient.put<{ saved: boolean }>('/settings/cpa-flow-control', payload)
}

export function previewCPAFlowControl(payload: unknown): Promise<unknown> {
  return apiClient.post<unknown>('/settings/cpa-flow-control/preview', payload)
}

export function previewCPAFlowControlMigration(payload: unknown): Promise<CPAFlowControlMigrationPreview> {
  return apiClient.post<CPAFlowControlMigrationPreview>('/settings/cpa-flow-control/migration-preview', payload)
}
