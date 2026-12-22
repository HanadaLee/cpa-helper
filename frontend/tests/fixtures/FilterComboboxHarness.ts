import { createApp, defineComponent, h, ref } from 'vue'
import FilterCombobox from '@/shared/ui/FilterCombobox.vue'
import type { FilterComboboxOption, FilterComboboxPrimitive } from '@/shared/ui/FilterCombobox.vue'

type HarnessValue = FilterComboboxPrimitive | FilterComboboxPrimitive[] | null

export interface FilterComboboxHarnessConfig {
  multiple: boolean
  options: FilterComboboxOption[]
}

export function mountFilterComboboxHarness(target: HTMLElement, config: FilterComboboxHarnessConfig) {
  const value = ref<HarnessValue>(config.multiple ? [] : null)
  const Root = defineComponent({
    setup() {
      return () => h('div', { class: 'filter-combobox-harness' }, [
        h(FilterCombobox, {
          modelValue: value.value,
          options: config.options,
          placeholder: config.multiple ? 'Multiple' : 'Single',
          multiple: config.multiple,
          'onUpdate:modelValue': (next: HarnessValue) => {
            value.value = Array.isArray(next) ? [...next] : next
            target.dataset.value = JSON.stringify(value.value)
          },
        }),
      ])
    },
  })
  const app = createApp(Root)
  app.mount(target)
  return () => app.unmount()
}
