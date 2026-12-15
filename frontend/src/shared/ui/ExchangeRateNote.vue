<script setup lang="ts">
import { exchangeRate } from '@/shared/composables/useExchangeRate'
import { useI18n } from '@/shared/i18n'
import { formatDateTime } from '@/shared/utils/format'

const { t } = useI18n()
</script>

<template>
  <p v-if="exchangeRate?.usd_cny" class="flex flex-wrap gap-x-3 gap-y-1 text-xs leading-relaxed text-muted-foreground">
    <span>{{ t('中国银行 · 中行折算价：', 'Bank of China · BOC conversion rate: ') }}1 USD = {{ exchangeRate.usd_cny.toFixed(4) }} CNY</span>
    <span v-if="exchangeRate.published_at">{{ t('发布时间', 'Published') }} {{ formatDateTime(exchangeRate.published_at) }} (UTC+8)</span>
    <span v-if="exchangeRate.fetched_at">{{ t('获取时间', 'Fetched') }} {{ formatDateTime(exchangeRate.fetched_at) }} (UTC+8)</span>
    <span>{{ t('人民币按当前牌价折算（含历史费用），仅供参考。计费以美元为准。', 'CNY estimates use the current rate, including for past charges. Billing remains in USD.') }}</span>
  </p>
</template>
