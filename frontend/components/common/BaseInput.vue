<script setup lang="ts">
interface Props {
  modelValue?: string | number
  label?: string
  placeholder?: string
  type?: string
  error?: string
  prefixIcon?: string
  suffixIcon?: string
  required?: boolean
  disabled?: boolean
  readonly?: boolean
  hint?: string
}

withDefaults(defineProps<Props>(), {
  modelValue: '',
  type: 'text',
  placeholder: '',
  required: false,
  disabled: false,
  readonly: false,
})

defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'blur', event: FocusEvent): void
  (e: 'focus', event: FocusEvent): void
}>()
</script>

<template>
  <div class="flex flex-col gap-2 w-full">
    <!-- Label -->
    <label
      v-if="label"
      class="text-xs font-medium text-neutral-700 dark:text-neutral-300 flex items-center justify-between"
    >
      <span>
        {{ label }}
        <span v-if="required" class="text-red-500">*</span>
      </span>
      <span v-if="hint && !error" class="text-neutral-400 font-normal">{{ hint }}</span>
    </label>

    <!-- Input wrapper -->
    <div class="relative flex items-center">
      <!-- Prefix icon -->
      <div
        v-if="prefixIcon"
        class="absolute left-4 flex items-center pointer-events-none text-neutral-400 dark:text-neutral-500"
      >
        <i :class="prefixIcon" />
      </div>

      <!-- Input element -->
      <input
        :type="type"
        :value="modelValue"
        :placeholder="placeholder"
        :disabled="disabled"
        :readonly="readonly"
        class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 placeholder:text-neutral-400 dark:placeholder:text-neutral-500 border rounded-md transition-colors focus:outline-none focus:ring-2 focus:ring-[#766a7a] disabled:bg-neutral-100 dark:disabled:bg-neutral-800 disabled:cursor-not-allowed"
        :class="[
          error
            ? 'border-red-500 focus:ring-red-500'
            : 'border-neutral-300 dark:border-neutral-700 focus:border-[#766a7a]',
          prefixIcon ? 'pl-8' : 'pl-4',
          suffixIcon ? 'pr-8' : 'pr-4',
          'py-2',
        ]"
        @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
        @blur="$emit('blur', $event)"
        @focus="$emit('focus', $event)"
      >

      <!-- Suffix icon -->
      <div
        v-if="suffixIcon"
        class="absolute right-4 flex items-center pointer-events-none text-neutral-400 dark:text-neutral-500"
      >
        <i :class="suffixIcon" />
      </div>
    </div>

    <!-- Error message -->
    <p v-if="error" class="text-xs text-red-500 font-normal">
      {{ error }}
    </p>
  </div>
</template>

