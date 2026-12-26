<template>
  <div class="flex items-start gap-4 min-w-0">
    <img
      v-if="branding.data.logos.document"
      :src="branding.data.logos.document"
      alt="Company logo"
      data-testid="document-logo"
      class="h-16 w-auto max-w-32 object-contain rounded-md bg-white p-2 shrink-0"
    >
    <div class="min-w-0">
      <div class="text-xl font-semibold font-heading">{{ branding.data.organization_name }}</div>
      <div v-if="branding.data.address" class="text-xs opacity-80 whitespace-pre-line">{{ branding.data.address }}</div>
      <div v-if="contact" class="text-xs opacity-80">{{ contact }}</div>
      <div v-if="branding.data.tax_id" class="text-xs opacity-80">Tax ID: {{ branding.data.tax_id }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useBrandingStore } from '~/stores/branding'

const branding = useBrandingStore()
const contact = computed(() => [branding.data.phone, branding.data.email].filter(Boolean).join(' • '))

onMounted(() => branding.load())
</script>
