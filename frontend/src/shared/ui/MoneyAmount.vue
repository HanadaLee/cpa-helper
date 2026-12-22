<script setup lang="ts">
import { computed } from 'vue'
import { formatUsd } from '@/shared/utils/format'

const props = defineProps<{
  value: number | null | undefined
  card?: boolean
  digits?: number
}>()
const text = computed(() => formatUsd(props.value, props.digits ?? 4))
const exactText = computed(() => formatUsd(props.value, 4))
const title = computed(() => (exactText.value !== text.value ? exactText.value : undefined))
</script>

<template>
  <span class="block whitespace-nowrap tabular-nums" :class="{ 'money-card': card }" :title="title">
    <span class="block leading-tight" :style="card ? { '--amount-length': text.length } : undefined">{{ text }}</span>
  </span>
</template>

<style scoped>
/* Fit large amounts to the actual card, not the viewport or table width. */
.money-card {
  container-type: inline-size;
}

.money-card > span {
  font-size: min(1em, calc(155cqi / var(--amount-length)));
}
</style>
