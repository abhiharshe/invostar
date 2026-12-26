<template>
  <div class="flex flex-col gap-2">
    <span class="text-xs font-medium text-neutral-700 dark:text-neutral-300">{{ label }}</span>
    <div class="h-32 rounded-md border border-dashed border-neutral-300 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-950 flex items-center justify-center p-4">
      <img v-if="branding.data.logos[kind]" :src="branding.data.logos[kind]" :alt="label" class="max-h-full max-w-full object-contain">
      <i v-else class="ri-image-line text-2xl text-neutral-400" />
    </div>
    <p class="text-xs text-neutral-500 dark:text-neutral-400">{{ hint }}</p>
    <div class="flex items-center gap-2">
      <BaseButton variant="outline" size="sm" icon="ri-upload-2-line" :loading="busy" @click="input?.click()">
        {{ branding.data.logos[kind] ? 'Replace' : 'Upload' }}
      </BaseButton>
      <BaseButton v-if="branding.data.logos[kind]" variant="outline" size="sm" :disabled="busy" @click="showRemove = true">
        Remove
      </BaseButton>
    </div>
    <p v-if="error" role="alert" class="text-xs text-status-danger">{{ error }}</p>
    <input ref="input" type="file" class="hidden" accept="image/png,image/jpeg,image/webp" :data-testid="`logo-input-${kind}`" @change="upload">
    <BaseConfirmDialog
      v-model="showRemove"
      title="Remove logo"
      :message="`Remove the ${label.toLowerCase()}?`"
      confirm-text="Remove logo"
      :loading="busy"
      @confirm="remove"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useApi } from '~/composables/useApi'
import { useBrandingStore, type LogoKind } from '~/stores/branding'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'

const props = defineProps<{ kind: LogoKind; label: string; hint: string }>()

const MAX_BYTES = 512 * 1024
const api = useApi()
const branding = useBrandingStore()
const input = ref<HTMLInputElement | null>(null)
const busy = ref(false)
const error = ref('')
const showRemove = ref(false)

function readAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

async function upload(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = '' // picking the same file again must fire again
  if (!file) return
  error.value = ''
  if (file.size > MAX_BYTES) {
    error.value = 'The image must be 512 KB or smaller'
    return
  }
  busy.value = true
  try {
    const res = await api.put(`/settings/branding/logos/${props.kind}`, { data_url: await readAsDataUrl(file) })
    if (!res.success) error.value = res.error?.message || 'The logo was not saved'
    else await branding.load()
  } catch {
    error.value = 'The file could not be read'
  } finally {
    busy.value = false
  }
}

async function remove() {
  busy.value = true
  error.value = ''
  const res = await api.delete(`/settings/branding/logos/${props.kind}`)
  if (!res.success) error.value = res.error?.message || 'The logo was not removed'
  else await branding.load()
  showRemove.value = false
  busy.value = false
}
</script>
