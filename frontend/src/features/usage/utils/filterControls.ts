import type { Component } from 'vue'

import type { UsageFilters } from '@/shared/types/api'

export type UsageFilterScope = NonNullable<UsageFilters['scope']>

export type UsageFilterKey =
  | 'user_id'
  | 'api_key_description'
  | 'model'
  | 'source_key'
  | 'user_tag_id'
  | 'resource_tag_id'
  | 'endpoint'
  | 'failed'

export interface UsageFilterOption {
  label: string
  value: string | number
}

export interface UsageFilterControl {
  icon: Component
  value: string | number | null
  options: UsageFilterOption[]
  placeholder: string
  searchPlaceholder: string
  emptyText: string
  searchable?: boolean
  onChange: (value: unknown) => void
}

export const USAGE_FILTER_ORDER: Record<UsageFilterScope, readonly UsageFilterKey[]> = {
  admin: [
    'user_id',
    'model',
    'source_key',
    'user_tag_id',
    'resource_tag_id',
    'endpoint',
    'failed',
  ],
  account: [
    'api_key_description',
    'model',
    'endpoint',
    'failed',
  ],
  shared: [
    'user_id',
    'model',
    'endpoint',
    'failed',
  ],
}
