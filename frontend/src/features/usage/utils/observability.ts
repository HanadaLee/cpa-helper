import { BEIJING_OFFSET_MS } from '@/shared/utils/beijingTime'
import { currentLanguage } from '@/shared/i18n'

export type ObservabilityGrain = 'hour' | 'day'

const OBSERVABILITY_HOURLY_MAX_RANGE_MS = 48 * 60 * 60 * 1000

export function observabilityGrainForRange(start: string, end: string): ObservabilityGrain {
  const duration = Date.parse(end) - Date.parse(start)
  return Number.isFinite(duration) && duration > 0 && duration <= OBSERVABILITY_HOURLY_MAX_RANGE_MS
    ? 'hour'
    : 'day'
}

export function throughputRate(tokens: number, durationMs: number): number | null {
  return durationMs > 0 ? (tokens * 1000) / durationMs : null
}

export function formatThroughput(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value) || value < 0) {
    return '--'
  }
  return `${new Intl.NumberFormat('en-US', { maximumFractionDigits: 1 }).format(value)} tok/s`
}

export function formatDurationMs(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value) || value < 0) {
    return '--'
  }
  if (value < 1000) {
    return `${Math.round(value)} ms`
  }
  const seconds = value / 1000
  if (seconds < 60) {
    const digits = seconds < 10 ? 2 : 1
    return `${seconds.toFixed(digits).replace(/\.0+$|(\.\d*?)0+$/, '$1')} s`
  }
  const minutes = Math.floor(seconds / 60)
  const remaining = Math.floor(seconds % 60)
  if (minutes < 60) {
    return `${minutes}m ${String(remaining).padStart(2, '0')}s`
  }
  const hours = Math.floor(minutes / 60)
  return `${hours}h ${String(minutes % 60).padStart(2, '0')}m`
}

export function formatFileSize(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value) || value < 0) {
    return '--'
  }
  if (value < 1024) {
    return `${Math.round(value)} B`
  }
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let size = value / 1024
  let index = 0
  while (size >= 1024 && index < units.length - 1) {
    size /= 1024
    index += 1
  }
  const digits = size < 10 ? 2 : size < 100 ? 1 : 0
  return `${size.toFixed(digits).replace(/\.0+$|(\.\d*?)0+$/, '$1')} ${units[index]}`
}

export function formatPercent(value: number | null | undefined, digits = 1): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '--'
  }
  return new Intl.NumberFormat(currentLanguage.value === 'zh' ? 'zh-CN' : 'en-US', {
    style: 'percent',
    minimumFractionDigits: 0,
    maximumFractionDigits: digits,
  }).format(value)
}

export function formatObservabilityBucket(value: number, grain: ObservabilityGrain): string {
  if (!Number.isFinite(value) || value <= 0) {
    return '--'
  }
  const beijing = new Date(value + BEIJING_OFFSET_MS)
  const pad = (part: number) => String(part).padStart(2, '0')
  const monthDay = `${pad(beijing.getUTCMonth() + 1)}-${pad(beijing.getUTCDate())}`
  if (grain === 'day') {
    return monthDay
  }
  return `${monthDay} ${pad(beijing.getUTCHours())}:00`
}
