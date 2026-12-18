import type { AccessResourceTag, AccessUserTag } from '@/features/access/api/accessApi'

type AccessTag = AccessUserTag | AccessResourceTag
type Translate = (zh: string, en: string) => string
interface AccessTagText {
  name: string
  description: string
  system_key: string
}

const systemTagNames: Record<string, [string, string]> = {
  all_users: ['所有用户', 'All users'],
  ungrouped_users: ['未分组用户', 'Ungrouped users'],
  all_credentials: ['所有凭证', 'All credentials'],
  ungrouped_credentials: ['未分组凭证', 'Ungrouped credentials'],
  administrator: ['管理员', 'Administrator'],
  credential_operator: ['凭证运维', 'Credential Operator'],
}

const systemTagDescriptions: Record<string, [string, string]> = {
  all_users: ['系统中的全部用户', 'Every user in the system'],
  ungrouped_users: ['未加入任何普通用户标签的用户', 'Users not assigned to any regular user tag'],
  all_credentials: ['全部认证凭证和上游 API Key', 'Every credential and upstream API key'],
  ungrouped_credentials: ['未加入任何普通资源标签的认证凭证和上游 API Key', 'Credentials and upstream API keys not assigned to any regular resource tag'],
  administrator: ['拥有全部平台管理权限', 'Full access to all platform management permissions'],
  credential_operator: ['管理凭证并查看全站洞察数据', 'Manage credentials and view site-wide insights'],
}

export function isSystemAccessTag(tag: Pick<AccessTag, 'is_system' | 'system_key'>): boolean {
  return tag.is_system || Boolean(tag.system_key)
}

export function accessTagName(tag: Pick<AccessTagText, 'name' | 'system_key'>, t: Translate): string {
  const localized = systemTagNames[tag.system_key]
  return localized ? t(localized[0], localized[1]) : tag.name
}

export function accessTagDescription(tag: Pick<AccessTagText, 'description' | 'system_key'>, t: Translate): string {
  const localized = systemTagDescriptions[tag.system_key]
  return localized ? t(localized[0], localized[1]) : tag.description
}

function systemTagOrder(tag: AccessTag): number {
  if (!isSystemAccessTag(tag)) return Number.MAX_SAFE_INTEGER
  switch (tag.system_key) {
    case 'all_users':
    case 'all_credentials':
      return 0
    case 'ungrouped_users':
    case 'ungrouped_credentials':
      return 1
    case 'administrator':
      return 2
    case 'credential_operator':
      return 3
    default:
      return 4
  }
}

export function orderAccessTags<T extends AccessTag>(tags: T[]): T[] {
  return tags
    .map((tag, index) => ({ tag, index }))
    .sort((left, right) => systemTagOrder(left.tag) - systemTagOrder(right.tag) || left.index - right.index)
    .map(({ tag }) => tag)
}

export function regularAccessTags<T extends AccessTag>(tags: T[]): T[] {
  return tags.filter((tag) => !isSystemAccessTag(tag))
}

export function assignableAccessTags<T extends AccessTag>(tags: T[]): T[] {
  return tags.filter((tag) => (
    !tag.is_system
    || tag.system_key === 'administrator'
    || tag.system_key === 'credential_operator'
  ))
}
