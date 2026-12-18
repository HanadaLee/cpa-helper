import { apiClient } from '@/shared/api/apiClient'
import type { PermissionDefinition } from '@/shared/types/api'

export interface AccessSyncMeta {
  last_success_at: string | null
  last_error: string
  updated_at: string | null
}

export interface AccessUpstreamRef {
  credential_id: string
  fingerprint: string
  key: string
}

export interface AccessUserTag {
  id: number
  name: string
  description: string
  created_at: string
  updated_at: string
  user_ids: number[]
  system_key: string
  is_system: boolean
}

export interface AccessResourceTag {
  id: number
  name: string
  description: string
  created_at: string
  updated_at: string
  upstreams: AccessUpstreamRef[]
  auth_files: string[]
  system_key: string
  is_system: boolean
}

export interface AccessPolicy {
  id: number
  name: string
  description: string
  effect: 'allow' | 'deny'
  enabled: boolean
  created_at: string
  updated_at: string
  user_tag_ids: number[]
  resource_tag_ids: number[]
  permissions: string[]
  system_key: string
  is_system: boolean
}

export interface AccessUserRow {
  id: number
  username: string
  nickname: string
  is_admin: boolean
  disabled: boolean
  api_key_count: number
  tag_ids: number[]
}

export interface AccessUpstreamOption {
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

export interface AccessCredentialOption {
  name: string
  key: string
  provider: string
  email: string
  label: string
}

export interface AccessResources {
  upstreams: AccessUpstreamOption[]
  credentials: AccessCredentialOption[]
  core_error: string
  sync: AccessSyncMeta
}

export interface AccessUserListResponse {
  items: AccessUserRow[]
  tags: AccessUserTag[]
  sync: AccessSyncMeta
}

export interface AccessListResponse<T> {
  items: T[]
  sync: AccessSyncMeta
}

export type AccessUserTagsResponse = AccessListResponse<AccessUserTag>

export interface AccessPoliciesResponse extends AccessListResponse<AccessPolicy> {
  permission_catalog?: PermissionDefinition[]
}

export interface AccessSaveResponse<T> {
  item: T
  sync: AccessSyncMeta
}

export interface AccessUserTagPayload {
  name: string
  description: string
  user_ids: number[]
}

export interface AccessResourceTagPayload {
  name: string
  description: string
  upstreams: string[]
  auth_files: string[]
}

export interface AccessPolicyPayload {
  name: string
  description: string
  effect: 'allow' | 'deny'
  enabled: boolean
  user_tag_ids: number[]
  resource_tag_ids: number[]
  permissions: string[]
}

export function listAccessUsers(): Promise<AccessUserListResponse> {
  return apiClient.get<AccessUserListResponse>('/access/users')
}

export function updateAccessUserTags(userId: number, tagIds: number[]): Promise<{ id: number; tag_ids: number[]; sync: AccessSyncMeta }> {
  return apiClient.put(`/access/users/${userId}`, { tag_ids: tagIds })
}

export function listUserTags(): Promise<AccessUserTagsResponse> {
  return apiClient.get<AccessUserTagsResponse>('/access/user-tags')
}

export function createUserTag(payload: AccessUserTagPayload): Promise<AccessSaveResponse<AccessUserTag>> {
  return apiClient.post<AccessSaveResponse<AccessUserTag>>('/access/user-tags', payload)
}

export function updateUserTag(id: number, payload: AccessUserTagPayload): Promise<AccessSaveResponse<AccessUserTag>> {
  return apiClient.put<AccessSaveResponse<AccessUserTag>>(`/access/user-tags/${id}`, payload)
}

export function deleteUserTag(id: number): Promise<{ sync: AccessSyncMeta }> {
  return apiClient.delete(`/access/user-tags/${id}`)
}

export function listResourceTags(): Promise<AccessListResponse<AccessResourceTag>> {
  return apiClient.get<AccessListResponse<AccessResourceTag>>('/access/resource-tags')
}

export function getAccessResources(): Promise<AccessResources> {
  return apiClient.get<AccessResources>('/access/resources')
}

export function createResourceTag(payload: AccessResourceTagPayload): Promise<AccessSaveResponse<AccessResourceTag>> {
  return apiClient.post<AccessSaveResponse<AccessResourceTag>>('/access/resource-tags', payload)
}

export function updateResourceTag(id: number, payload: AccessResourceTagPayload): Promise<AccessSaveResponse<AccessResourceTag>> {
  return apiClient.put<AccessSaveResponse<AccessResourceTag>>(`/access/resource-tags/${id}`, payload)
}

export function updateResourceTagAuthFiles(id: number, authFiles: string[]): Promise<AccessSaveResponse<AccessResourceTag>> {
  return apiClient.put<AccessSaveResponse<AccessResourceTag>>(`/access/resource-tags/${id}/auth-files`, { auth_files: authFiles })
}

export function updateResourceTagUpstreams(id: number, upstreams: string[]): Promise<AccessSaveResponse<AccessResourceTag>> {
  return apiClient.put<AccessSaveResponse<AccessResourceTag>>(`/access/resource-tags/${id}/upstreams`, { upstreams })
}

export function deleteResourceTag(id: number): Promise<{ sync: AccessSyncMeta }> {
  return apiClient.delete(`/access/resource-tags/${id}`)
}

export function listAccessPolicies(): Promise<AccessPoliciesResponse> {
  return apiClient.get<AccessPoliciesResponse>('/access/policies')
}

export function createAccessPolicy(payload: AccessPolicyPayload): Promise<AccessSaveResponse<AccessPolicy>> {
  return apiClient.post<AccessSaveResponse<AccessPolicy>>('/access/policies', payload)
}

export function updateAccessPolicy(id: number, payload: AccessPolicyPayload): Promise<AccessSaveResponse<AccessPolicy>> {
  return apiClient.put<AccessSaveResponse<AccessPolicy>>(`/access/policies/${id}`, payload)
}

export function deleteAccessPolicy(id: number): Promise<{ sync: AccessSyncMeta }> {
  return apiClient.delete(`/access/policies/${id}`)
}

export function synchronizeAccess(): Promise<{ sync: AccessSyncMeta }> {
  return apiClient.post('/access/sync')
}
