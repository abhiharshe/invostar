<script setup lang="ts">
interface Props {
  variant?: 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger'
  size?: 'sm' | 'md' | 'lg'
  icon?: string
  iconPosition?: 'left' | 'right'
  loading?: boolean
  disabled?: boolean
  type?: 'button' | 'submit' | 'reset'
}

const props = withDefaults(defineProps<Props>(), {
  variant: 'primary',
  size: 'md',
  iconPosition: 'left',
  loading: false,
  disabled: false,
  type: 'button',
})

const emit = defineEmits<{
  (e: 'click', event: MouseEvent): void
}>()

const variantClasses = computed(() => {
  switch (props.variant) {
    case 'primary':
      return 'bg-primary hover:bg-primary-hover active:bg-primary-hover text-white border-transparent'
    case 'secondary':
      return 'bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-200 border-neutral-200 dark:border-neutral-700'
    case 'outline':
      return 'bg-transparent hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-700 dark:text-neutral-200 border-neutral-300 dark:border-neutral-700'
    case 'ghost':
      return 'bg-transparent hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border-transparent'
    case 'danger':
      return 'bg-red-600 hover:bg-red-700 text-white border-transparent'
    default:
      return 'bg-primary text-white border-transparent'
  }
})

const sizeClasses = computed(() => {
  switch (props.size) {
    case 'sm':
      return 'px-2 py-2 text-xs gap-2 rounded'
    case 'lg':
      return 'px-6 py-4 text-base gap-4 rounded-md'
    case 'md':
    default:
      return 'px-4 py-2 text-sm gap-2 rounded-md'
  }
})
</script>

<template>
  <button
    :type="type"
    :disabled="disabled || loading"
    class="inline-flex items-center justify-center font-medium border transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed select-none focus:outline-none focus:ring-2 focus:ring-primary focus:ring-offset-2 dark:focus:ring-offset-neutral-900"
    :class="[variantClasses, sizeClasses]"
    @click="emit('click', $event)"
  >
    <!-- Loading spinner icon -->
    <i v-if="loading" class="ri-loader-4-line animate-spin" />

    <!-- Left icon -->
    <i v-else-if="icon && iconPosition === 'left'" :class="icon" />

    <!-- Button label slot -->
    <slot />

    <!-- Right icon -->
    <i v-if="!loading && icon && iconPosition === 'right'" :class="icon" />
  </button>
</template>

