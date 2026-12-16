<script setup lang="ts">
import { computed } from 'vue'
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { validUpstreamWeight } from '@/features/upstreams/api/upstreamApi'
import { useI18n } from '@/shared/i18n'

const props = defineProps<{ id: string; keyNumber?: number }>()
const weight = defineModel<number | null>({ required: true })
const { t } = useI18n()
const invalid = computed(() => !validUpstreamWeight(weight.value))
const label = computed(() => props.keyNumber === undefined
  ? t('轮询权重', 'Routing weight')
  : t(`轮询权重 #${props.keyNumber}`, `Routing weight #${props.keyNumber}`))
</script>

<template>
  <Field :data-invalid="invalid || undefined">
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <Input
      :id="id"
      type="number"
      step="1"
      max="1000000"
      :model-value="weight ?? ''"
      :aria-invalid="invalid"
      :placeholder="t('留空使用默认权重 1', 'Leave empty for the default weight of 1')"
      @update:model-value="value => weight = value === '' ? null : Number(value)"
    />
    <FieldError v-if="invalid">{{ t('请输入不超过 1000000 的整数', 'Enter an integer no greater than 1000000') }}</FieldError>
    <FieldDescription v-else-if="keyNumber === undefined">
      {{ t('仅加权轮询时生效，非正数不参与加权轮询。', 'Only applies to weighted round robin. Non-positive weights exclude this key.') }}
    </FieldDescription>
  </Field>
</template>
