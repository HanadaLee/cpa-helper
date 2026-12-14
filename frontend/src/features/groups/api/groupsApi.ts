import { apiClient } from '@/shared/api/apiClient'

export interface ResourceGroupRef {
  id: number
  name: string
}

export interface ResourceGroupSyncMeta {
  last_success_at: string | null
  last_error: string
  updated_at: string | null
}

export interface ResourceGroupUpstreamRef {
  credential_id: string
  fingerprint: string
  key: string
}

export interface ResourceGroup {
  id: number
  name: string
  description: string
  created_at: string
  updated_at: string
  user_ids: number[]
  upstreams: ResourceGroupUpstreamRef[]
  auth_files: string[]
}

export interface ResourceGroupPayload {
  name: string
  description: string
  user_ids: number[]
  upstreams: string[]
  auth_files: string[]
}

export interface ResourceGroupUserOption {
  id: number
  username: string
  nickname: string
  is_admin: boolean
  disabled: boolean
  api_key_count: number
}

export interface ResourceGroupUpstreamOption {
  section: string
  family: string
  group_index: number
  key_index: number
  group_name: string
  credential_id: string
  key: string
  fingerprint: string
  base_url: string
  key_hint: string
  assignable: boolean
}

export interface ResourceGroupCredentialOption {
  name: string
  key: string
  provider: string
  email: string
  label: string
}

export interface ResourceGroupResources {
  users: ResourceGroupUserOption[]
  upstreams: ResourceGroupUpstreamOption[]
  credentials: ResourceGroupCredentialOption[]
  core_error: string
  sync: ResourceGroupSyncMeta
}

export interface ResourceGroupListResponse {
  items: ResourceGroup[]
  sync: ResourceGroupSyncMeta
}

export interface ResourceGroupSaveResponse {
  item: ResourceGroup
  sync: ResourceGroupSyncMeta
}

export function listResourceGroups(): Promise<ResourceGroupListResponse> {
  return apiClient.get<ResourceGroupListResponse>('/groups')
}

export function getResourceGroupResources(): Promise<ResourceGroupResources> {
  return apiClient.get<ResourceGroupResources>('/groups/resources')
}

export function createResourceGroup(payload: ResourceGroupPayload): Promise<ResourceGroupSaveResponse> {
  return apiClient.post<ResourceGroupSaveResponse>('/groups', payload)
}

export function updateResourceGroup(id: number, payload: ResourceGroupPayload): Promise<ResourceGroupSaveResponse> {
  return apiClient.put<ResourceGroupSaveResponse>(`/groups/${id}`, payload)
}

export function deleteResourceGroup(id: number): Promise<{ sync: ResourceGroupSyncMeta }> {
  return apiClient.delete<{ sync: ResourceGroupSyncMeta }>(`/groups/${id}`)
}

export function synchronizeResourceGroups(): Promise<{ sync: ResourceGroupSyncMeta }> {
  return apiClient.post<{ sync: ResourceGroupSyncMeta }>('/groups/sync')
}
