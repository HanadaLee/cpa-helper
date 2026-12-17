<script setup lang="ts">
import { computed } from 'vue'

import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  USAGE_FILTER_ORDER,
  type UsageFilterControl,
  type UsageFilterKey,
  type UsageFilterScope,
} from '@/features/usage/utils/filterControls'
import DateTimeRangePicker from '@/shared/ui/DateTimeRangePicker.vue'
import FilterCombobox from '@/shared/ui/FilterCombobox.vue'
import { useI18n } from '@/shared/i18n'

interface QuickRangeOption {
  key: string
  label: string
}

const props = withDefaults(defineProps<{
  scope: UsageFilterScope
  quickRanges: QuickRangeOption[]
  activeQuickRange: string | null
  dateRange: [number, number] | null
  filters: Partial<Record<UsageFilterKey, UsageFilterControl>>
  loading?: boolean
  clearableRange?: boolean
}>(), {
  loading: false,
  clearableRange: false,
})

const emit = defineEmits<{
  (event: 'update:quickRange', value: unknown): void
  (event: 'update:dateRange', value: [number, number] | null): void
  (event: 'filter'): void
}>()

const { t } = useI18n()

const orderedFilters = computed(() =>
  USAGE_FILTER_ORDER[props.scope].flatMap((key) => {
    const control = props.filters[key]
    return control ? [{ key, control }] : []
  }),
)
</script>

<template>
  <div class="usage-filter-bar" :data-filter-scope="scope">
    <div class="usage-filter-time-row">
      <Tabs
        class="usage-quick-ranges"
        :model-value="activeQuickRange ?? undefined"
        @update:model-value="emit('update:quickRange', $event)"
      >
        <TabsList
          class="usage-quick-range-options grid h-8 w-full grid-cols-6"
          :aria-label="t('快捷时间范围', 'Quick time ranges')"
        >
          <TabsTrigger
            v-for="option in quickRanges"
            :key="option.key"
            :value="option.key"
            class="min-w-0 justify-center px-2 text-center"
            :aria-label="option.label"
          >
            {{ option.label }}
          </TabsTrigger>
        </TabsList>
      </Tabs>
      <DateTimeRangePicker
        :model-value="dateRange"
        class="usage-range-picker"
        :clearable="clearableRange"
        @update:model-value="emit('update:dateRange', $event)"
      />
    </div>

    <div class="usage-filter-field-row">
      <div
        class="usage-filter-fields"
        :class="`is-${scope}`"
        :data-filter-order="orderedFilters.map(item => item.key).join(',')"
      >
        <FilterCombobox
          v-for="item in orderedFilters"
          :key="item.key"
          class="usage-filter-combobox"
          :model-value="item.control.value"
          :options="item.control.options"
          :placeholder="item.control.placeholder"
          :search-placeholder="item.control.searchPlaceholder"
          :empty-text="item.control.emptyText"
          :icon="item.control.icon"
          :searchable="item.control.searchable"
          @update:model-value="item.control.onChange"
        />
      </div>
      <Button
        class="usage-filter-submit"
        variant="outline"
        :disabled="loading"
        @click="emit('filter')"
      >
        <Spinner v-if="loading" data-icon="inline-start" />
        {{ t('筛选', 'Filter') }}
      </Button>
    </div>
  </div>
</template>

<style scoped>
.usage-filter-bar {
  display: grid;
  gap: 12px;
  min-width: 0;
}

.usage-filter-time-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(460px, 520px);
  gap: 10px;
  align-items: center;
  min-width: 0;
}

.usage-quick-ranges,
.usage-range-picker {
  min-width: 0;
  width: 100%;
}

.usage-filter-field-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
  align-items: stretch;
  min-width: 0;
}

.usage-filter-fields {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 8px;
  min-width: 0;
}

.usage-filter-fields.is-account,
.usage-filter-fields.is-shared {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.usage-filter-combobox {
  min-width: 0;
  width: 100%;
}

.usage-filter-submit {
  min-width: 88px;
}

@media (max-width: 1320px) {
  .usage-filter-fields.is-admin {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@media (max-width: 1100px) {
  .usage-filter-time-row {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 860px) {
  .usage-filter-fields.is-admin {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .usage-filter-fields.is-account,
  .usage-filter-fields.is-shared {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .usage-filter-bar {
    gap: 10px;
  }

  .usage-filter-field-row {
    grid-template-columns: minmax(0, 1fr);
  }

  .usage-filter-submit {
    width: 100%;
  }
}

@media (max-width: 520px) {
  .usage-filter-fields.is-admin,
  .usage-filter-fields.is-account,
  .usage-filter-fields.is-shared {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
