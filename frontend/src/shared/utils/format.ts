import { exchangeRate } from '@/shared/composables/useExchangeRate'
import { currentLanguage } from '@/shared/i18n'
import { BEIJING_OFFSET, BEIJING_OFFSET_MS } from './beijingTime'

export { BEIJING_TIME_ZONE, beijingDayRange } from './beijingTime'

export function formatInteger(value: number): string {
  return new Intl.NumberFormat(currentLanguage.value === 'zh' ? 'zh-CN' : 'en-US', {
    maximumFractionDigits: 0,
  }).format(value)
}

export function formatCompact(value: number): string {
  return new Intl.NumberFormat('en-US', {
    notation: 'compact',
    compactDisplay: 'short',
    maximumFractionDigits: 1,
  }).format(value)
}

const moneyNumber = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 4,
  maximumFractionDigits: 4,
})

function currencyAmount(value: number, symbol: '$' | '¥'): string {
  const amount = moneyNumber.format(Math.abs(value))
  // A nonzero charge must not look free, even if just one currency rounds to zero.
  if (value !== 0 && amount === '0.0000') return `${value < 0 ? '>-' : '<'}${symbol}0.0001`
  return `${value < 0 ? '-' : ''}${symbol}${amount}`
}

export function formatApproxCny(usd: number): string {
  const rate = exchangeRate.value?.usd_cny
  if (!rate) return ''
  const cny = usd * rate
  return Number.isFinite(cny) ? currencyAmount(cny, '¥') : ''
}

export function formatUsdParts(value: number | null | undefined): [string, string?] {
  if (typeof value !== 'number' || !Number.isFinite(value)) return ['-']
  const usd = currencyAmount(value, '$')
  const cny = formatApproxCny(value)
  return cny ? [usd, cny] : [usd]
}

export function formatUsd(value: number | null | undefined, separator: ' ' | '\n' = ' '): string {
  return formatUsdParts(value).join(separator)
}

export function formatModelPrice(value: number, multiplier: number): string {
  return formatUsd(value * multiplier, '\n')
}

type DateTimeValue = string | number | Date | null | undefined

function parseDisplayDate(value: Exclude<DateTimeValue, null | undefined>): Date | null {
  if (value instanceof Date) {
    return Number.isNaN(value.getTime()) ? null : value
  }
  if (typeof value === 'number') {
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? null : parsed
  }
  const localMatch = value.match(
    /^(\d{4})-(\d{2})-(\d{2})(?:[ T](\d{2}):(\d{2})(?::(\d{2})(?:\.(\d{1,3})\d*)?)?)?$/,
  )
  if (localMatch) {
    const [, year, month, day, hour = '0', minute = '0', second = '0', millisecond = '0'] =
      localMatch
    return new Date(
      `${year}-${month}-${day}T${hour.padStart(2, '0')}:${minute.padStart(2, '0')}:${second.padStart(2, '0')}.${millisecond.padEnd(3, '0')}${BEIJING_OFFSET}`,
    )
  }
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? null : parsed
}

export function formatDateTime(
  value: DateTimeValue,
): string {
  if (value === null || value === undefined || value === '') {
    return '-'
  }
  const date = parseDisplayDate(value)
  if (!date) {
    return '-'
  }
  const beijing = new Date(date.getTime() + BEIJING_OFFSET_MS)
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${beijing.getUTCFullYear()}-${pad(beijing.getUTCMonth() + 1)}-${pad(beijing.getUTCDate())} ${pad(beijing.getUTCHours())}:${pad(beijing.getUTCMinutes())}:${pad(beijing.getUTCSeconds())}`
}

export function formatRelativeTime(value: string | null, now = Date.now()): string {
  if (!value) {
    return '-'
  }
  const date = parseDisplayDate(value)
  if (!date) {
    return '-'
  }

  const elapsedSeconds = Math.max(0, Math.floor((now - date.getTime()) / 1000))
  let amount: number
  let zhUnit: string
  let enUnit: string
  if (elapsedSeconds < 60) {
    amount = elapsedSeconds
    zhUnit = '秒'
    enUnit = 'second'
  } else if (elapsedSeconds < 60 * 60) {
    amount = Math.floor(elapsedSeconds / 60)
    zhUnit = '分钟'
    enUnit = 'minute'
  } else if (elapsedSeconds < 24 * 60 * 60) {
    amount = Math.floor(elapsedSeconds / (60 * 60))
    zhUnit = '小时'
    enUnit = 'hour'
  } else {
    amount = Math.floor(elapsedSeconds / (24 * 60 * 60))
    zhUnit = '天'
    enUnit = 'day'
  }
  if (currentLanguage.value === 'zh') {
    return `${amount}${zhUnit}前`
  }
  return `${amount} ${enUnit}${amount === 1 ? '' : 's'} ago`
}

export function formatLocalDateTimeParam(value: number): string {
  const date = new Date(value + BEIJING_OFFSET_MS)
  const pad = (part: number) => String(part).padStart(2, '0')
  return [
    `${date.getUTCFullYear()}-${pad(date.getUTCMonth() + 1)}-${pad(date.getUTCDate())}`,
    `${pad(date.getUTCHours())}:${pad(date.getUTCMinutes())}:${pad(date.getUTCSeconds())}${BEIJING_OFFSET}`,
  ].join('T')
}

export function jsonPretty(value: unknown): string {
  return JSON.stringify(value, null, 2)
}
