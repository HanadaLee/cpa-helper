import { computed, ref } from 'vue'
import { currentLanguage } from '@/shared/i18n'
import type { BrandingResponse } from '@/shared/types/api'

const defaults: BrandingResponse = {
  brand_name_zh: 'CPA-Helper',
  brand_name_en: 'CPA-Helper',
  brand_subtitle_zh: '边缘网关管理平台',
  brand_subtitle_en: 'Edge Gateway Management Platform',
}

// Until the public settings resolve, leave branding blank rather than flashing another name.
const branding = ref<BrandingResponse | null>(null)
export const brandName = computed(() => branding.value?.[`brand_name_${currentLanguage.value}`] ?? '')
export const brandSubtitle = computed(() => branding.value?.[`brand_subtitle_${currentLanguage.value}`] ?? '')

export function applyBranding(value?: Partial<BrandingResponse> | null) {
  const next = { ...(branding.value ?? defaults) }
  for (const key of Object.keys(defaults) as (keyof BrandingResponse)[]) {
    const text = value?.[key]
    if (typeof text === 'string' && text.trim()) next[key] = text.trim()
  }
  branding.value = next
}
