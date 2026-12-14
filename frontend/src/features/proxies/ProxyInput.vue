<script setup lang="ts">
import { ref } from 'vue'
import { Check, ChevronDown } from '@lucide/vue'
import { InputGroup, InputGroupInput, InputGroupAddon, InputGroupButton } from '@/components/ui/input-group'
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem } from '@/components/ui/dropdown-menu'
import { useI18n } from '@/shared/i18n'
import { listProxies, proxyLabel, type ProxyServer } from './proxies'

defineProps<{ id?: string; disabled?: boolean; placeholder?: string }>()
const value = defineModel<string>({ required: true })
const { t } = useI18n()
const items = ref<ProxyServer[]>([])
const loading = ref(false)
const failed = ref(false)
async function onOpen(open: boolean) {
  if (!open || loading.value) return
  loading.value = true
  failed.value = false
  items.value = []
  try { items.value = await listProxies() } catch { failed.value = true } finally { loading.value = false }
}
</script>

<template>
  <InputGroup class="min-w-0">
    <InputGroupInput :id="id" v-model="value" :disabled="disabled" autocomplete="off" :placeholder="placeholder || t('选择或输入代理 URL', 'Select or enter proxy URL')" />
    <InputGroupAddon align="inline-end">
      <DropdownMenu @update:open="onOpen">
        <DropdownMenuTrigger as-child>
          <InputGroupButton size="icon-xs" :disabled="disabled" :aria-label="t('选择代理', 'Choose proxy')"><ChevronDown /></InputGroupButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" class="w-80 max-w-[90vw]">
          <DropdownMenuGroup>
            <DropdownMenuItem v-if="value" @select="value = ''">{{ t('清空选择', 'Clear selection') }}</DropdownMenuItem>
            <DropdownMenuItem v-if="loading" disabled>{{ t('加载中…', 'Loading…') }}</DropdownMenuItem>
            <DropdownMenuItem v-else-if="failed" disabled>{{ t('加载代理失败，可手动输入', 'Could not load proxies. Enter a URL manually.') }}</DropdownMenuItem>
            <DropdownMenuItem v-else-if="!items.length" disabled>{{ t('暂无代理，可手动输入', 'No saved proxies. Enter a URL manually.') }}</DropdownMenuItem>
            <DropdownMenuItem v-for="item in items" :key="item.id" @select="value = item.url">
              <span class="truncate">{{ item.name ? `${item.name} · ` : '' }}{{ proxyLabel(item.url) }}</span>
              <Check v-if="item.url === value" />
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
    </InputGroupAddon>
  </InputGroup>
</template>
