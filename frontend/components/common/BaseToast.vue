<template>
  <div class="fixed bottom-4 left-4 z-50 flex flex-col gap-2 w-full max-w-sm pointer-events-none" aria-live="polite">
    <div
      v-for="t in toasts"
      :key="t.id"
      role="status"
      class="pointer-events-auto flex items-center gap-2 px-4 py-2 rounded-md border bg-white dark:bg-neutral-800 shadow-xs text-xs font-medium text-neutral-800 dark:text-neutral-200"
      :class="t.kind === 'success' ? 'border-status-success/40' : 'border-status-warning/40'"
    >
      <i
        class="text-base"
        :class="t.kind === 'success' ? 'ri-checkbox-circle-line text-status-success' : 'ri-error-warning-line text-status-warning'"
      />
      <span class="flex-1">{{ t.message }}</span>
      <button type="button" class="text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300" aria-label="Dismiss" @click="dismiss(t.id)">
        <i class="ri-close-line text-base" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useToast } from '~/composables/useToast'

const { toasts, dismiss } = useToast()
</script>
