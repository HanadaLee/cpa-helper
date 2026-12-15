import { useLocalStorage } from '@vueuse/core'
import { computed, readonly, shallowRef, watch } from 'vue'
import { apiClient } from '@/shared/api/apiClient'
import { beijingDayRange } from '@/shared/utils/beijingTime'

interface ExchangeRate {
  usd_cny: number | null
  published_at: string | null
  fetched_at: string | null
}

const quote = shallowRef<ExchangeRate | null>(null)
export const exchangeRate = readonly(quote)

const preferredCurrency = useLocalStorage<'USD' | 'CNY'>('cpa-helper-currency', 'USD', { writeDefaults: false })
// Keep the preference when a rate is temporarily unavailable, but never label USD as CNY.
export const displayCurrency = computed(() => preferredCurrency.value === 'CNY' && quote.value?.usd_cny ? 'CNY' : 'USD')
export const currencySymbol = computed(() => displayCurrency.value === 'CNY' ? '¥' : '$')

export function toggleCurrency() {
  if (!quote.value?.usd_cny) return
  preferredCurrency.value = displayCurrency.value === 'USD' ? 'CNY' : 'USD'
}

// One subscription for the signed-in app, not one request per view or table cell.
export function useExchangeRateSync(userId: () => number | undefined) {
  watch(userId, (id, _, onCleanup) => {
    if (id === undefined) return
    let timer: number
    let nextRefresh = 0
    let sequence = 0

    function schedule(at: number) {
      nextRefresh = at
      window.clearTimeout(timer)
      timer = window.setTimeout(refreshIfDue, Math.max(1, at - Date.now()))
    }

    async function refreshIfDue() {
      const now = Date.now()
      if (now < nextRefresh) return schedule(nextRefresh)
      const request = ++sequence
      const [today, midnight] = beijingDayRange(0, now)
      // Even a successful early fetch can precede the 10:00 Beijing sync.
      const afterMorningSync = today + (10 * 60 + 5) * 60_000
      const nextCheck = now < afterMorningSync ? afterMorningSync : midnight
      schedule(nextCheck)
      let data: ExchangeRate
      try {
        data = await apiClient.get<ExchangeRate>('/exchange-rate')
      } catch {
        // A transport error is not an empty quote. Cleanup clears it on user change.
        if (request === sequence) schedule(Math.min(nextCheck, Date.now() + 15 * 60_000))
        return
      }
      if (request !== sequence) return
      if (data && typeof data.usd_cny === 'number' && Number.isFinite(data.usd_cny) && data.usd_cny > 0) {
        quote.value = data
        if (now < afterMorningSync || (data.fetched_at && Date.parse(data.fetched_at) >= today)) return
      } else {
        quote.value = null
      }
      schedule(Math.min(nextCheck, Date.now() + 15 * 60_000))
    }

    void refreshIfDue()
    document.addEventListener('visibilitychange', refreshIfDue)
    window.addEventListener('pageshow', refreshIfDue)
    onCleanup(() => {
      sequence++
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', refreshIfDue)
      window.removeEventListener('pageshow', refreshIfDue)
      quote.value = null
    })
  }, { immediate: true })
}
