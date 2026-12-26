<template>
  <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
    <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
      <i class="ri-database-2-line text-primary text-lg" />
      <h2 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Database Backup</h2>
    </div>

    <p class="text-xs text-neutral-500 dark:text-neutral-400">
      Downloads the whole database as one file. It includes customer details and password hashes, so keep it somewhere private.
      To restore it, use <span class="font-mono">pg_restore</span> on the server.
    </p>

    <p v-if="message" role="alert" class="text-xs text-red-600 dark:text-red-400">{{ message }}</p>

    <BaseButton
      variant="outline"
      icon="ri-download-2-line"
      data-testid="database-backup-download"
      :loading="isDownloading"
      :disabled="!isAvailable"
      @click="download"
    >
      Download Backup
    </BaseButton>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'
import BaseButton from '~/components/common/BaseButton.vue'

const api = useApi()
const toast = useToast()
const isAvailable = ref(false)
const isDownloading = ref(false)
const message = ref('')

async function checkStatus() {
  const res = await api.get<{ available: boolean; reason?: string }>('/settings/database/backup')
  isAvailable.value = !!res.data?.available
  message.value = res.success ? res.data?.reason ?? '' : res.error?.message || 'Could not check the backup service'
}

async function download() {
  isDownloading.value = true
  message.value = ''
  // On success $fetch hands back the file itself; on failure useApi returns its error envelope.
  const res: unknown = await api.post('/settings/database/backup', undefined, { responseType: 'blob' })
  if (res instanceof Blob) {
    const url = URL.createObjectURL(res)
    const link = document.createElement('a')
    link.href = url
    link.download = `invostar-backup-${new Date().toISOString().slice(0, 19).replace(/[-:]/g, '').replace('T', '-')}.dump`
    link.click()
    URL.revokeObjectURL(url)
    toast.success('Backup downloaded')
  } else {
    message.value = 'The backup could not be downloaded. Check the server log for the reason.'
  }
  isDownloading.value = false
}

onMounted(checkStatus)
</script>
