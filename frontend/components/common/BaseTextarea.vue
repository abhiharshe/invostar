<template>
  <div class="w-full">
    <div v-if="label || $slots.label" class="flex items-center justify-between mb-2">
      <label :for="id" class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">
        <slot name="label">{{ label }}</slot>
        <span v-if="required" class="text-rose-500 ml-0.5">*</span>
      </label>
      <span
        v-if="maxlength && showCount"
        class="text-xs font-normal text-neutral-400 dark:text-neutral-500"
      >
        {{ String(modelValue || '').length }}/{{ maxlength }}
      </span>
    </div>

    <textarea
      :id="id"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :readonly="readonly"
      :rows="rows"
      :maxlength="maxlength"
      :class="[
        'w-full rounded-md border text-sm transition-colors outline-none resize-y',
        'bg-white text-neutral-900 placeholder:text-neutral-400',
        'dark:bg-neutral-900 dark:text-neutral-100 dark:placeholder:text-neutral-500',
        'p-4 font-normal',
        error
          ? 'border-rose-500 focus:border-rose-500 focus:ring-1 focus:ring-rose-500'
          : 'border-neutral-200 dark:border-neutral-800 focus:border-primary focus:ring-1 focus:ring-primary',
        disabled ? 'bg-neutral-100 text-neutral-400 cursor-not-allowed dark:bg-neutral-800 dark:text-neutral-500' : '',
      ]"
      @input="handleInput"
    />

    <p v-if="error" class="mt-2 text-xs font-medium text-rose-500">
      {{ error }}
    </p>
    <p v-else-if="hint" class="mt-2 text-xs font-normal text-neutral-500 dark:text-neutral-400">
      {{ hint }}
    </p>
  </div>
</template>

<script setup lang="ts">
interface Props {
  modelValue?: string | number
  id?: string
  label?: string
  placeholder?: string
  hint?: string
  error?: string
  disabled?: boolean
  readonly?: boolean
  required?: boolean
  rows?: number
  maxlength?: number
  showCount?: boolean
}

withDefaults(defineProps<Props>(), {
  modelValue: '',
  id: () => `textarea-${Math.random().toString(36).slice(2, 9)}`,
  label: '',
  placeholder: '',
  hint: '',
  error: '',
  disabled: false,
  readonly: false,
  required: false,
  rows: 4,
  maxlength: undefined,
  showCount: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: string): void
}>()

function handleInput(event: Event) {
  const target = event.target as HTMLTextAreaElement
  emit('update:modelValue', target.value)
}
</script>

