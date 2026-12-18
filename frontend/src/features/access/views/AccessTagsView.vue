<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ShieldCheck, UserRound, Network } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import ResourceTagsPanel from '@/features/access/components/ResourceTagsPanel.vue'
import UserTagsPanel from '@/features/access/components/UserTagsPanel.vue'
import { synchronizeAccess } from '@/features/access/api/accessApi'
import { hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import { useI18n } from '@/shared/i18n'

const { errorText, t } = useI18n()
const { currentUser } = useCurrentUser()
const canManageUserTags = computed(() => hasPermission(currentUser.value, PERMISSIONS.accessUserTagsManage))
const canManageResourceTags = computed(() => hasPermission(currentUser.value, PERMISSIONS.accessResourceTagsManage))
const canSyncAccess = computed(() => hasPermission(currentUser.value, PERMISSIONS.accessPoliciesManage))
const visibleTabs = computed<Array<'users' | 'resources'>>(() => [
  ...(canManageUserTags.value ? ['users' as const] : []),
  ...(canManageResourceTags.value ? ['resources' as const] : []),
])
const activeTab = ref<'users' | 'resources'>(canManageUserTags.value ? 'users' : 'resources')
const synchronizing = ref(false)
const reloadKey = ref(0)

watch(visibleTabs, (tabs) => {
  if (tabs.length && !tabs.includes(activeTab.value)) activeTab.value = tabs[0]!
}, { immediate: true })

async function syncAccess() {
  if (synchronizing.value) return
  synchronizing.value = true
  try {
    const response = await synchronizeAccess()
    if (response.sync.last_error) {
      toast.error(t(`授权同步失败：${response.sync.last_error}`, `Authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(t('授权已同步', 'Authorization synchronized'))
    }
    reloadKey.value += 1
  } catch (error) {
    toast.error(errorText(error, '授权同步失败', 'Failed to synchronize authorization'))
  } finally {
    synchronizing.value = false
  }
}
</script>

<template>
  <section class="page flex flex-col gap-5">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('标签管理', 'Tag Management') }}</h1>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button v-if="canSyncAccess" variant="outline" :disabled="synchronizing" @click="syncAccess">
          <Spinner v-if="synchronizing" data-icon="inline-start" /><ShieldCheck v-else data-icon="inline-start" />
          {{ t('同步授权', 'Sync permissions') }}
        </Button>
      </div>
    </div>

    <Tabs v-model="activeTab" class="@container/tags gap-4">
      <TabsList class="grid max-w-full" :class="visibleTabs.length > 1 ? 'grid-cols-2' : 'grid-cols-1'" :aria-label="t('标签类型', 'Tag type')">
        <TabsTrigger v-if="canManageUserTags" value="users" class="px-3"><UserRound data-icon="inline-start" />{{ t('用户标签', 'User Tags') }}</TabsTrigger>
        <TabsTrigger v-if="canManageResourceTags" value="resources" class="px-3"><Network data-icon="inline-start" />{{ t('资源标签', 'Resource Tags') }}</TabsTrigger>
      </TabsList>
      <TabsContent v-if="canManageUserTags" value="users">
        <UserTagsPanel :key="`users-${reloadKey}`" />
      </TabsContent>
      <TabsContent v-if="canManageResourceTags" value="resources">
        <ResourceTagsPanel :key="`resources-${reloadKey}`" />
      </TabsContent>
    </Tabs>
  </section>
</template>

<style scoped>
@container tags (width < 44rem) {
  :deep(.tag-table thead) {
    position: absolute;
    clip-path: inset(50%);
    width: 1px;
    height: 1px;
    overflow: hidden;
  }

  :deep(.tag-table:has(.tag-row)),
  :deep(.tag-table tbody:has(.tag-row)) {
    display: block;
  }

  :deep(.tag-row) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 2px 8px;
    padding: 10px 12px;
  }

  :deep(.tag-row td) {
    grid-column: 1;
    min-width: 0;
    padding: 0;
  }

  :deep(.tag-row .tag-actions) {
    grid-column: 2;
    grid-row: 1 / -1;
  }
}
</style>
