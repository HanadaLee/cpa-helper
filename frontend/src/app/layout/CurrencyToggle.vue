<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { currencySymbol, displayCurrency, exchangeRate, toggleCurrency } from '@/shared/composables/useExchangeRate'
import { useI18n } from '@/shared/i18n'
import { formatDateTime } from '@/shared/utils/format'

const { t } = useI18n()
</script>

<template>
  <Tooltip>
    <TooltipTrigger as-child>
      <Button
        variant="ghost"
        size="icon"
        class="text-base font-semibold"
        data-testid="currency-toggle"
        :aria-label="t('切换货币', 'Switch currency')"
        :aria-pressed="displayCurrency === 'CNY'"
        :aria-disabled="!exchangeRate?.usd_cny"
        @click="toggleCurrency"
      >
        {{ currencySymbol }}
      </Button>
    </TooltipTrigger>
    <TooltipContent side="bottom" align="end" :side-offset="6" class="flex-col items-start">
      <template v-if="exchangeRate?.usd_cny">
        <span class="font-medium tabular-nums">$1 = ¥{{ exchangeRate.usd_cny.toFixed(4) }}</span>
        <span>{{ t('中行折算价', 'Bank of China conversion rate') }}<template v-if="exchangeRate.published_at"> · {{ formatDateTime(exchangeRate.published_at) }} (UTC+8)</template></span>
      </template>
      <span v-else>{{ t('汇率暂不可用', 'Exchange rate unavailable') }}</span>
    </TooltipContent>
  </Tooltip>
</template>
