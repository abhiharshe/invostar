<template>
  <div class="flex items-start gap-4">
    <button
      type="button"
      role="switch"
      :aria-checked="modelValue"
      :disabled="disabled"
      :class="[
        'relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary focus:ring-offset-2',
        modelValue ? 'bg-primary' : 'bg-neutral-200 dark:bg-neutral-700',
        disabled ? 'opacity-50 cursor-not-allowed' : '',
      ]"
      @click="toggle"
    >
      <span
        aria-hidden="true"
        :class="[
          'pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
          modelValue ? 'translate-x-5' : 'translate-x-0',
        ]"
      />
    </button>
    <div v-if="label || hint" class="select-none">
      <label
        v-if="label"
        class="text-sm font-medium text-neutral-900 dark:text-neutral-100 cursor-pointer"
        @click="!disabled && toggle()"
      >
        {{ label }}
      </label>
      <p v-if="hint" class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-0">
        {{ hint }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
interface Props {
  modelValue?: boolean
  label?: string
  hint?: string
  disabled?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: false,
  label: '',
  hint: '',
  disabled: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
}>()

function toggle() {
  if (!props.disabled) {
    emit('update:modelValue', !props.modelValue)
  }
}
</script>

