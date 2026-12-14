<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Activity } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { apiClient } from '@/shared/api/apiClient'
import { useI18n } from '@/shared/i18n'
import {
  composeProxyURL,
  parseProxyURL,
  testProxyURL,
  type ProxyProtocol,
  type ProxyServer,
} from './proxies'

type LatencyState = { status: 'idle' | 'loading' | 'ok' | 'error'; ms?: number; message?: string }

const props = withDefaults(defineProps<{
  open: boolean
  proxy?: ProxyServer | null
  lockConnection?: boolean
}>(), {
  proxy: null,
  lockConnection: false,
})
const emit = defineEmits<{
  'update:open': [value: boolean]
  saved: [value: { name: string; url: string }]
}>()

const { errorText, t } = useI18n()
const saving = ref(false)
const formName = ref('')
const formProtocol = ref<ProxyProtocol>('socks5')
const formHost = ref('')
const formPort = ref('1080')
const formUsername = ref('')
const formPassword = ref('')
const draftTest = ref<LatencyState>({ status: 'idle' })
const composedURL = computed(() => composeProxyURL({
  protocol: formProtocol.value,
  host: formHost.value,
  port: formPort.value,
  username: formUsername.value,
  password: formPassword.value,
  hasAuth: Boolean(formUsername.value || formPassword.value),
}))

function resetForm(proxy?: ProxyServer | null) {
  const parsed = proxy ? parseProxyURL(proxy.url) : parseProxyURL('')
  formName.value = proxy?.name ?? ''
  formProtocol.value = parsed.protocol
  formHost.value = parsed.host
  formPort.value = parsed.port
  formUsername.value = parsed.username
  formPassword.value = parsed.password
  draftTest.value = { status: 'idle' }
}

watch(() => props.open, (open) => {
  if (open) resetForm(props.proxy)
})

function close() {
  if (!saving.value) emit('update:open', false)
}

async function save() {
  const url = composedURL.value
  if (!formName.value.trim()) {
    toast.error(t('请输入代理名称', 'Proxy name is required'))
    return
  }
  if (!url) {
    toast.error(t('请输入有效的代理地址', 'Enter a valid proxy host'))
    return
  }
  saving.value = true
  try {
    const payload = { name: formName.value.trim(), url }
    if (props.proxy?.id) {
      await apiClient.put(`/proxies/${props.proxy.id}`, payload)
    } else {
      await apiClient.post('/proxies', payload)
    }
    toast.success(t('代理已保存', 'Proxy saved'))
    emit('update:open', false)
    emit('saved', payload)
  } catch (error) {
    toast.error(errorText(error, '保存代理失败', 'Failed to save proxy'))
  } finally {
    saving.value = false
  }
}

async function test() {
  const url = composedURL.value
  if (!url || draftTest.value.status === 'loading') return
  draftTest.value = { status: 'loading' }
  try {
    const result = await testProxyURL(url)
    draftTest.value = { status: 'ok', ms: result.latency_ms }
  } catch (error) {
    draftTest.value = { status: 'error', message: errorText(error, '延迟测试失败', 'Latency test failed') }
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent v-if="open" class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-xl">
      <DialogHeader>
        <DialogTitle>{{ proxy?.id ? t('编辑代理', 'Edit proxy') : t('新增代理', 'Add proxy') }}</DialogTitle>
        <DialogDescription>
          {{ t('配置代理协议、地址和可选认证。修改地址会同步更新全局、上游和关联认证文件；保存后可在上游或凭证中直接选择。', 'Configure protocol, address and optional authentication. Changing the address updates global settings, upstreams and linked auth files; saved proxies can be selected directly in upstreams and credentials.') }}
        </DialogDescription>
      </DialogHeader>

      <FieldGroup>
        <Field>
          <FieldLabel for="proxy-name">{{ t('名称', 'Name') }}</FieldLabel>
          <Input id="proxy-name" v-model="formName" maxlength="128" :disabled="saving" />
        </Field>
        <div class="grid gap-3 sm:grid-cols-[140px_minmax(0,1fr)_110px]">
          <Field>
            <FieldLabel for="proxy-protocol">{{ t('协议', 'Protocol') }}</FieldLabel>
            <Select v-model="formProtocol" :disabled="lockConnection || saving">
              <SelectTrigger id="proxy-protocol" class="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="http">HTTP</SelectItem>
                  <SelectItem value="https">HTTPS</SelectItem>
                  <SelectItem value="socks5">SOCKS5</SelectItem>
                  <SelectItem value="socks5h">SOCKS5H</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel for="proxy-host">{{ t('地址', 'Address') }}</FieldLabel>
            <Input id="proxy-host" v-model="formHost" :disabled="lockConnection || saving" placeholder="127.0.0.1" autocomplete="off" />
          </Field>
          <Field>
            <FieldLabel for="proxy-port">{{ t('端口', 'Port') }}</FieldLabel>
            <Input id="proxy-port" v-model="formPort" :disabled="lockConnection || saving" inputmode="numeric" placeholder="1080" autocomplete="off" />
          </Field>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <Field>
            <FieldLabel for="proxy-username">{{ t('认证用户名（可选）', 'Username (optional)') }}</FieldLabel>
            <Input id="proxy-username" v-model="formUsername" :disabled="lockConnection || saving" autocomplete="off" />
          </Field>
          <Field>
            <FieldLabel for="proxy-password">{{ t('认证密码（可选）', 'Password (optional)') }}</FieldLabel>
            <Input id="proxy-password" v-model="formPassword" type="password" :disabled="lockConnection || saving" autocomplete="new-password" />
          </Field>
        </div>
        <FieldDescription v-if="lockConnection">
          {{ t('当前代理正作为全局代理使用，修改地址前请先取消全局开关。', 'This proxy is currently global. Turn off its global switch before changing protocol, address or authentication.') }}
        </FieldDescription>
        <div class="flex flex-wrap items-center gap-2 rounded-lg bg-muted/50 px-3 py-2">
          <code class="min-w-0 flex-1 truncate text-xs">{{ composedURL || '—' }}</code>
          <Button type="button" variant="outline" size="sm" :disabled="saving || !composedURL || draftTest.status === 'loading'" @click="test">
            <Spinner v-if="draftTest.status === 'loading'" data-icon="inline-start" /><Activity v-else data-icon="inline-start" />
            {{ t('测试连接', 'Test connection') }}
          </Button>
          <Badge v-if="draftTest.status === 'ok'" variant="secondary" class="tabular-nums">{{ draftTest.ms }} ms</Badge>
          <Badge v-else-if="draftTest.status === 'error'" variant="destructive" :title="draftTest.message">{{ t('失败', 'Failed') }}</Badge>
        </div>
        <FieldDescription>{{ t('延迟测试通过所选代理访问 https://www.gstatic.com/generate_204。', 'Latency tests request https://www.gstatic.com/generate_204 through the selected proxy.') }}</FieldDescription>
      </FieldGroup>

      <DialogFooter>
        <Button variant="outline" :disabled="saving" @click="close">{{ t('取消', 'Cancel') }}</Button>
        <Button :disabled="saving || !formName.trim() || !composedURL" @click="save">
          <Spinner v-if="saving" data-icon="inline-start" />
          {{ t('保存', 'Save') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
