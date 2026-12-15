<script setup lang="ts">
import { computed } from 'vue'
import { formatUsdParts } from '@/shared/utils/format'

const props = defineProps<{ value: number | null | undefined; card?: boolean }>()
const parts = computed(() => formatUsdParts(props.value))
</script>

<template>
  <span class="block whitespace-nowrap tabular-nums" :class="{ 'money-card': card }">
    <span class="money-lines block leading-tight" :style="card ? { '--amount-length': Math.max(parts[0].length, parts[1]?.length ?? 0) } : undefined">
      <span class="block">{{ parts[0] }}</span>
      <span v-if="parts[1]" class="money-cny block font-medium text-muted-foreground">{{ ' ' + parts[1] }}</span>
    </span>
  </span>
</template>

<style scoped>
.money-cny {
  font-size: 0.9em;
}

/* Fit the longer currency to the actual card, not the viewport or table width. */
.money-card {
  container-type: inline-size;
}

.money-card .money-lines {
  font-size: min(1em, calc(155cqi / var(--amount-length)));
}

.money-card .money-cny {
  margin-top: 0.125rem;
  font-size: 0.8em;
}
</style>
