export const BEIJING_TIME_ZONE = 'Asia/Shanghai'
export const BEIJING_OFFSET = '+08:00'
export const BEIJING_OFFSET_MS = 8 * 60 * 60 * 1000

export function beijingDayRange(dayOffset = 0, now = Date.now()): [number, number] {
  const beijing = new Date(now + BEIJING_OFFSET_MS)
  const start = Date.UTC(
    beijing.getUTCFullYear(),
    beijing.getUTCMonth(),
    beijing.getUTCDate() + dayOffset,
  ) - BEIJING_OFFSET_MS
  return [start, start + 24 * 60 * 60 * 1000]
}

export function clampDateRangeToNow(range: [number, number], now = Date.now()): [number, number] {
  return [range[0], Math.min(range[1], now)]
}
