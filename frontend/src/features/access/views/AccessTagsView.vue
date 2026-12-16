<script setup lang="ts">
import { ref } from 'vue'
import { ShieldCheck, UserRound, Network } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import ResourceTagsPanel from '@/features/access/components/ResourceTagsPanel.vue'
import UserTagsPanel from '@/features/access/components/UserTagsPanel.vue'
import { synchronizeAccess } from '@/features/access/api/accessApi'
import { useI18n } from '@/shared/i18n'

const { errorText, t } = useI18n()
const activeTab = ref<'users' | 'resources'>('users')
const synchronizing = ref(false)
const reloadKey = ref(0)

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
        <Button variant="outline" :disabled="synchronizing" @click="syncAccess">
          <Spinner v-if="synchronizing" data-icon="inline-start" /><ShieldCheck v-else data-icon="inline-start" />
          {{ t('同步授权', 'Sync permissions') }}
        </Button>
      </div>
    </div>

    <Tabs v-model="activeTab" class="gap-4">
      <TabsList>
        <TabsTrigger value="users"><UserRound data-icon="inline-start" />{{ t('用户标签', 'User Tags') }}</TabsTrigger>
        <TabsTrigger value="resources"><Network data-icon="inline-start" />{{ t('资源标签', 'Resource Tags') }}</TabsTrigger>
      </TabsList>
      <TabsContent value="users">
        <UserTagsPanel :key="`users-${reloadKey}`" />
      </TabsContent>
      <TabsContent value="resources">
        <ResourceTagsPanel :key="`resources-${reloadKey}`" />
      </TabsContent>
    </Tabs>
  </section>
</template>
