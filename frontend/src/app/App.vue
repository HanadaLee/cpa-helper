<script setup lang="ts">
import { onBeforeUnmount, onMounted, watchEffect } from 'vue'
import AppStartupSkeleton from '@/app/layout/AppStartupSkeleton.vue'
import { useAppStartup } from '@/app/state/appStartup'
import { applyBranding, brandName, brandSubtitle } from '@/app/state/branding'
import { Toaster } from '@/components/ui/sonner'
import { getBranding } from '@/features/settings/api/settingsApi'
import type { BrandingResponse } from '@/shared/types/api'
import ConfirmDialogProvider from '@/shared/ui/ConfirmDialogProvider.vue'

const { isAppReady } = useAppStartup()

function handleBrandingUpdated(event: Event) {
  applyBranding((event as CustomEvent<Partial<BrandingResponse>>).detail)
}

watchEffect(() => {
  if (brandName.value) document.title = `${brandName.value} - ${brandSubtitle.value}`
})

onMounted(() => {
  window.addEventListener('cpa:branding-updated', handleBrandingUpdated)
  void getBranding()
    .then(value => { if (!brandName.value) applyBranding(value) })
    .catch(() => applyBranding())
})

onBeforeUnmount(() => {
  window.removeEventListener('cpa:branding-updated', handleBrandingUpdated)
})
</script>

<template>
  <ConfirmDialogProvider>
    <AppStartupSkeleton v-if="!isAppReady" />
    <RouterView v-else />
    <Toaster rich-colors position="top-center" />
  </ConfirmDialogProvider>
</template>
