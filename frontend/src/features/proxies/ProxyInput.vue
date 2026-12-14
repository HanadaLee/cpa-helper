<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, ChevronDown, Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useI18n } from '@/shared/i18n'
import ProxyEditorDialog from './ProxyEditorDialog.vue'
import { listProxies, proxyLabel, type ProxyServer } from './proxies'

const props = defineProps<{ id?: string; disabled?: boolean; placeholder?: string }>()
const value = defineModel<string>({ required: true })
const { t } = useI18n()
const items = ref<ProxyServer[]>([])
const loading = ref(false)
const failed = ref(false)
const createOpen = ref(false)

const displayLabel = computed(() => {
  if (!value.value) return props.placeholder || t('选择代理', 'Select a proxy')
  const selected = items.value.find(item => item.url === value.value)
  return selected ? `${selected.name ? `${selected.name} · ` : ''}${proxyLabel(selected.url)}` : proxyLabel(value.value)
})

async function load() {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    items.value = await listProxies()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

async function onOpen(open: boolean) {
  if (open) await load()
}

async function handleCreated(proxy: { url: string }) {
  await load()
  value.value = proxy.url
}
</script>

<template>
  <div class="min-w-0">
    <DropdownMenu @update:open="onOpen">
      <DropdownMenuTrigger as-child>
        <Button
          :id="id"
          type="button"
          variant="outline"
          class="w-full min-w-0 justify-between gap-2 px-3 font-normal"
          :disabled="disabled"
          :aria-label="t('选择代理', 'Choose proxy')"
        >
          <span class="truncate" :class="{ 'text-muted-foreground': !value }">{{ displayLabel }}</span>
          <ChevronDown class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" class="w-80 max-w-[90vw]">
        <DropdownMenuGroup>
          <DropdownMenuItem :disabled="!value" @select="value = ''">
            <span>{{ t('清空选择', 'Clear selection') }}</span>
            <Check v-if="!value" />
          </DropdownMenuItem>
          <DropdownMenuItem @select="createOpen = true">
            <Plus />
            <span>{{ t('创建新代理', 'Create new proxy') }}</span>
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuLabel>{{ t('已保存的代理', 'Saved proxies') }}</DropdownMenuLabel>
          <DropdownMenuItem v-if="loading" disabled>{{ t('加载中…', 'Loading…') }}</DropdownMenuItem>
          <DropdownMenuItem v-else-if="failed" disabled>{{ t('加载代理失败', 'Could not load proxies') }}</DropdownMenuItem>
          <DropdownMenuItem v-else-if="!items.length" disabled>{{ t('暂无代理', 'No saved proxies') }}</DropdownMenuItem>
          <DropdownMenuItem v-for="item in items" :key="item.id" @select="value = item.url">
            <span class="truncate">{{ item.name ? `${item.name} · ` : '' }}{{ proxyLabel(item.url) }}</span>
            <Check v-if="item.url === value" />
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
    <ProxyEditorDialog v-model:open="createOpen" @saved="handleCreated" />
  </div>
</template>
