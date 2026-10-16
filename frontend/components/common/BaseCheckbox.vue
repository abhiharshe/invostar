<template>
  <label
    :class="[
      'inline-flex items-start gap-2 select-none',
      disabled ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
    ]"
  >
    <div class="relative flex items-center justify-center pt-0.5">
      <input
        type="checkbox"
        :checked="isChecked"
        :value="value"
        :disabled="disabled"
        class="sr-only peer"
        @change="handleChange"
      />
      <div
        :class="[
          'w-4 h-4 rounded border flex items-center justify-center transition-colors',
          isChecked
            ? 'bg-primary border-primary text-white'
            : 'bg-white border-neutral-300 dark:bg-neutral-900 dark:border-neutral-700 peer-focus:border-primary',
        ]"
      >
        <i v-if="isChecked" class="ri-check-line text-xs font-semibold" />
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
  modelValue?: boolean | any[]
  value?: any
  label?: string
  hint?: string
  disabled?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: false,
  value: undefined,
  label: '',
  hint: '',
  disabled: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean | any[]): void
}>()

const isChecked = computed(() => {
  if (Array.isArray(props.modelValue)) {
    return props.modelValue.includes(props.value)
  }
  return Boolean(props.modelValue)
})

function handleChange(event: Event) {
  const target = event.target as HTMLInputElement
  if (Array.isArray(props.modelValue)) {
    const list = [...props.modelValue]
    if (target.checked) {
      list.push(props.value)
    } else {
      const idx = list.indexOf(props.value)
      if (idx > -1) list.splice(idx, 1)
    }
    emit('update:modelValue', list)
  } else {
    emit('update:modelValue', target.checked)
  }
}
</script>

