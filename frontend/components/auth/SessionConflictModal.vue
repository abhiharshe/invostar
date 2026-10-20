<template>
  <BaseModal
    :model-value="modelValue"
    title="Session Security Alert"
    size="md"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="space-y-4">
      <div class="flex items-start gap-4">
        <div class="w-10 h-10 rounded-full bg-amber-50 dark:bg-amber-950/40 text-amber-600 dark:text-amber-400 flex items-center justify-center shrink-0">
          <i class="ri-alert-line text-xl" />
        </div>
        <div class="space-y-1">
          <h4 class="text-sm font-semibold text-neutral-900 dark:text-white">
            Active Session Detected Elsewhere
          </h4>
          <p class="text-xs text-neutral-600 dark:text-neutral-400 leading-relaxed">
            Invostar enforces single-device session concurrency to safeguard retail and accounting transactions. An active terminal is currently logged in on another device or browser.
          </p>
        </div>
      </div>

      <div class="p-3 rounded-md bg-neutral-100 dark:bg-neutral-800 text-xs text-neutral-700 dark:text-neutral-300 space-y-1">
        <div class="flex justify-between">
          <span class="text-neutral-500">Current Device:</span>
          <span class="font-medium text-neutral-900 dark:text-white">{{ currentDevice }}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-neutral-500">Action:</span>
          <span class="font-medium text-amber-600 dark:text-amber-400">Previous token will be revoked</span>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex items-center justify-end gap-2">
        <BaseButton
          variant="outline"
          size="sm"
          @click="$emit('cancel')"
        >
          Cancel
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          icon="ri-logout-circle-r-line"
          @click="$emit('confirm')"
        >
          Take Over Session
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import BaseModal from '~/components/common/BaseModal.vue'
import BaseButton from '~/components/common/BaseButton.vue'

defineProps<{
  modelValue: boolean
}>()

defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

const currentDevice = computed(() => {
  if (typeof navigator !== 'undefined') {
    return navigator.userAgent.includes('Mac')
      ? 'macOS Terminal'
      : navigator.userAgent.includes('Windows')
      ? 'Windows Terminal'
      : 'Web Terminal'
  }
  return 'Web Terminal'
})
</script>
