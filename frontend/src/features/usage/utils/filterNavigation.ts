import type { LocationQuery, LocationQueryRaw } from 'vue-router'

const ADMIN_USAGE_PATHS = ['/admin/usage', '/admin/billing', '/admin/records'] as const
const ACCOUNT_USAGE_PATHS = ['/account/usage', '/account/records'] as const

const ADMIN_FILTER_KEYS = [
  'user_id',
  'model',
  'source_key',
  'source_label',
  'user_tag_id',
  'resource_tag_id',
  'endpoint',
  'failed',
] as const
const ACCOUNT_FILTER_KEYS = [
  'api_key_description',
  'model',
  'endpoint',
  'failed',
] as const

const QUICK_RANGES_BY_PATH: Record<string, ReadonlySet<string>> = {
  '/admin/usage': new Set(['today', 'yesterday', 'last24h', 'last3d', 'last7d', 'last30d']),
  '/admin/billing': new Set(['today', 'yesterday', 'last24h', 'last3d', 'last7d', 'last30d']),
  '/admin/records': new Set(['today', 'yesterday', 'last24h', 'last3d', 'last7d', 'all']),
  '/account/usage': new Set(['today', 'yesterday', 'last24h', 'last3d', 'last7d', 'last30d']),
  '/account/records': new Set(['today', 'yesterday', 'last24h', 'last3d', 'last7d', 'all']),
}

function queryText(value: LocationQuery[string] | undefined): string | null {
  if (typeof value === 'string' && value) return value
  if (Array.isArray(value)) {
    const first = value.find(item => typeof item === 'string' && item)
    return typeof first === 'string' ? first : null
  }
  return null
}

function inPathGroup(path: string, paths: readonly string[]): boolean {
  return paths.includes(path)
}

// Keep cross-page filters in the URL. Unsupported time selectors are not passed
// through directly; Records can still preserve a History/Billing last-30-day
// window by receiving an equivalent custom start/end pair.
export function usageFilterNavigationQuery(
  fromPath: string,
  toPath: string,
  currentQuery: LocationQuery,
): LocationQueryRaw {
  const adminTransition = inPathGroup(fromPath, ADMIN_USAGE_PATHS) && inPathGroup(toPath, ADMIN_USAGE_PATHS)
  const accountTransition = inPathGroup(fromPath, ACCOUNT_USAGE_PATHS) && inPathGroup(toPath, ACCOUNT_USAGE_PATHS)
  if (!adminTransition && !accountTransition) return {}

  const nextQuery: Record<string, string> = {}
  const filterKeys = adminTransition ? ADMIN_FILTER_KEYS : ACCOUNT_FILTER_KEYS
  for (const key of filterKeys) {
    const value = queryText(currentQuery[key])
    if (value !== null) nextQuery[key] = value
  }

  const targetQuickRanges = QUICK_RANGES_BY_PATH[toPath]
  const quickRange = queryText(currentQuery.quick_range)
  if (quickRange && targetQuickRanges?.has(quickRange)) {
    nextQuery.quick_range = quickRange
  }

  const start = queryText(currentQuery.start)
  const end = queryText(currentQuery.end)
  if (start && end) {
    nextQuery.start = start
    nextQuery.end = end
  } else if (quickRange === 'last30d' && toPath.endsWith('/records')) {
    const rangeEnd = Date.now()
    nextQuery.start = new Date(rangeEnd - 30 * 24 * 60 * 60 * 1000).toISOString()
    nextQuery.end = new Date(rangeEnd).toISOString()
  }

  if (queryText(currentQuery.range) === 'all' && toPath.endsWith('/records')) {
    nextQuery.range = 'all'
    delete nextQuery.start
    delete nextQuery.end
  }

  return nextQuery
}
