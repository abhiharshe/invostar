<template>
  <BaseModal
    :model-value="modelValue"
    size="sm"
    :closable="!loading"
    @update:model-value="$emit('update:modelValue', $event)"
    @close="$emit('cancel')"
  >
    <template #header>
      <div class="flex items-center gap-4 min-w-0">
        <div
          :class="[
            'w-10 h-10 rounded-full flex items-center justify-center shrink-0',
            variant === 'danger'
              ? 'bg-rose-50 text-rose-600 dark:bg-rose-950/40 dark:text-rose-400'
              : 'bg-amber-50 text-amber-600 dark:bg-amber-950/40 dark:text-amber-400',
          ]"
        >
          <i
            :class="[
              variant === 'danger' ? 'ri-error-warning-line' : 'ri-question-line',
              'text-xl',
            ]"
          />
        </div>
        <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
          {{ title }}
        </h3>
      </div>
    </template>

    <p class="text-sm font-normal text-neutral-600 dark:text-neutral-400">
      {{ message }}
    </p>

    <template #footer>
      <BaseButton
        variant="outline"
        size="sm"
        :disabled="loading"
        @click="handleCancel"
      >
        {{ cancelText }}
      </BaseButton>
      <BaseButton
        :variant="variant === 'danger' ? 'danger' : 'filled'"
        size="sm"
        :loading="loading"
        @click="handleConfirm"
      >
        {{ confirmText }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import BaseModal from './BaseModal.vue'
import BaseButton from './BaseButton.vue'

interface Props {
  modelValue?: boolean
  title?: string
  message?: string
  confirmText?: string
  cancelText?: string
  variant?: 'danger' | 'warning'
  loading?: boolean
}

withDefaults(defineProps<Props>(), {
  modelValue: false,
  title: 'Confirm Action',
  message: 'Are you sure you want to proceed? This action cannot be undone.',
  confirmText: 'Confirm',
  cancelText: 'Cancel',
  variant: 'danger',
  loading: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

function handleConfirm() {
  emit('confirm')
}

function handleCancel() {
  emit('cancel')
  emit('update:modelValue', false)
}
</script>

