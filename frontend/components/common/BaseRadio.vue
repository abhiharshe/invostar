<template>
  <label
    :class="[
      'inline-flex items-start gap-2 select-none',
      disabled ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
    ]"
  >
    <div class="relative flex items-center justify-center pt-0.5">
      <input
        type="radio"
        :checked="isChecked"
        :value="value"
        :name="name"
        :disabled="disabled"
        class="sr-only peer"
        @change="$emit('update:modelValue', value)"
      />
      <div
        :class="[
          'w-4 h-4 rounded-full border flex items-center justify-center transition-colors',
          isChecked
            ? 'border-primary bg-white dark:bg-neutral-900'
            : 'border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-900 peer-focus:border-primary',
        ]"
      >
        <div
          v-if="isChecked"
          class="w-2 h-2 rounded-full bg-primary"
        />
      </div>
    </div>
    <div v-if="label || hint || $slots.default" class="text-sm">
      <span class="font-normal text-neutral-800 dark:text-neutral-200">
        <slot>{{ label }}</slot>
      </span>
      <p v-if="hint" class="text-xs text-neutral-500 dark:text-neutral-400 mt-0">
        {{ hint }}
      </p>
    </div>
  </label>
</template>

<script setup lang="ts">
import { computed } from 'vue'

interface Props {
  modelValue?: any
  value: any
  name?: string
  label?: string
  hint?: string
  disabled?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: undefined,
  name: '',
  label: '',
  hint: '',
  disabled: false,
})

defineEmits<{
  (e: 'update:modelValue', val: any): void
}>()

const isChecked = computed(() => props.modelValue === props.value)
</script>

