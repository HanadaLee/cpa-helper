<script setup lang="ts">
import { brandName, brandSubtitle } from '@/app/state/branding'
import { logoUrl } from '@/shared/utils/assets'

defineProps<{ sectionLabel: string }>()
</script>

<template>
  <main class="flex min-h-dvh bg-background px-4 py-8">
    <section class="m-auto flex w-full max-w-[420px] min-w-0 flex-col items-center gap-6" :aria-label="sectionLabel">
      <header class="flex w-full flex-col items-center gap-2 text-center wrap-anywhere">
        <img :src="logoUrl" alt="" width="56" height="56" class="mb-1 size-14 rounded-xl border bg-card object-contain">
        <h1 v-if="brandName" class="text-2xl leading-tight font-semibold text-foreground">{{ brandName }}</h1>
        <p v-if="brandSubtitle" class="text-sm text-muted-foreground">{{ brandSubtitle }}</p>
      </header>
      <slot />
    </section>
  </main>
</template>
