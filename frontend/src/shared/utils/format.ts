import { displayCurrency, exchangeRate } from '@/shared/composables/useExchangeRate'
import { currentLanguage } from '@/shared/i18n'
import { BEIJING_OFFSET, BEIJING_OFFSET_MS } from './beijingTime'

export { BEIJING_TIME_ZONE, beijingDayRange, clampDateRangeToNow } from './beijingTime'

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

const moneyNumberFormatters = new Map<number, Intl.NumberFormat>()

function moneyNumber(digits: number): Intl.NumberFormat {
  let formatter = moneyNumberFormatters.get(digits)
  if (!formatter) {
    formatter = new Intl.NumberFormat('en-US', {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    })
    moneyNumberFormatters.set(digits, formatter)
  }
  return formatter
}

function currencyAmount(value: number, symbol: '$' | '¥', digits: number): string {
  const amount = moneyNumber(digits).format(Math.abs(value))
  // A nonzero charge must not look free.
  if (value !== 0 && amount === moneyNumber(digits).format(0)) {
    const smallest = digits === 0 ? '1' : `0.${'0'.repeat(Math.max(0, digits - 1))}1`
    return `${value < 0 ? '>-' : '<'}${symbol}${smallest}`
  }
  return `${value < 0 ? '-' : ''}${symbol}${amount}`
}

// Inputs are always USD. Convert only at display time, before rounding.
export function formatUsd(value: number | null | undefined, digits = 4): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '-'
  const precision = Math.max(0, Math.min(8, Math.trunc(digits)))
  const rate = displayCurrency.value === 'CNY' && exchangeRate.value?.usd_cny
  if (!rate) return currencyAmount(value, '$', precision)
  const cny = value * rate
  return Number.isFinite(cny) ? currencyAmount(cny, '¥', precision) : '-'
}

export function formatModelPrice(value: number, multiplier: number): string {
  return formatUsd(value * multiplier)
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
