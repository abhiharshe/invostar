<template>
  <div>
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
    <BaseToast />
  </div>
</template>

<script setup lang="ts">
import { useHead } from '#imports'
import { computed, watch } from 'vue'
import BaseToast from '~/components/common/BaseToast.vue'
import { useThemeMode } from '~/composables/useThemeMode'
import { useBrandingStore } from '~/stores/branding'
import { themeAttrs } from '~/utils/theme'

const branding = useBrandingStore()
const { applyOrgDefault } = useThemeMode()
// Branding only loads in the browser, so this never runs on the server.
watch(() => branding.data.default_color_mode, (mode) => { if (mode) applyOrgDefault(mode) })


useHead({
  htmlAttrs: computed(() => themeAttrs(branding.theme)),
  titleTemplate: (titleChunk) => {
    return titleChunk ? `${titleChunk} — Invostar ERP` : 'Invostar ERP & High-Speed POS'
  },
  meta: [
    { name: 'description', content: 'High-Performance Modular ERP & Web POS Platform' },
    { name: 'viewport', content: 'width=device-width, initial-scale=1, maximum-scale=1' },
  ],
  link: [
    { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' },
  ],
})
</script>

