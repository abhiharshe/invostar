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
import BaseToast from '~/components/common/BaseToast.vue'

useHead({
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

