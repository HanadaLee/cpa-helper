import { apiClient } from '@/shared/api/apiClient'
import type {
  RbacPermissionDefinition,
  RbacRole,
  RbacRolePayload,
  RbacRolesResponse,
} from '@/shared/types/api'

export function listRbacRoles(): Promise<RbacRolesResponse> {
  return apiClient.get<RbacRolesResponse>('/rbac/roles')
}

export function listRbacPermissions(): Promise<{ items: RbacPermissionDefinition[] }> {
  return apiClient.get<{ items: RbacPermissionDefinition[] }>('/rbac/permissions')
}

export function createRbacRole(payload: RbacRolePayload): Promise<RbacRole> {
  return apiClient.post<RbacRole>('/rbac/roles', payload)
}

export function updateRbacRole(id: number, payload: RbacRolePayload): Promise<RbacRole> {
  return apiClient.put<RbacRole>(`/rbac/roles/${id}`, payload)
}

export function deleteRbacRole(id: number): Promise<void> {
  return apiClient.delete(`/rbac/roles/${id}`)
}
