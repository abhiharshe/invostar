<template>
  <span
    :class="[
      'inline-flex items-center font-medium rounded-full transition-colors',
      sizeClasses[size],
      variantClasses[variant],
    ]"
  >
    <span
      v-if="dot"
      :class="[
        'rounded-full',
        dotSizeClasses[size],
        dotColorClasses[variant],
      ]"
    />
    <i v-if="icon" :class="[icon, 'text-xs']" />
    <span><slot>{{ label }}</slot></span>
  </span>
</template>

<script setup lang="ts">
type BadgeVariant = 'primary' | 'success' | 'warning' | 'danger' | 'neutral'
type BadgeSize = 'sm' | 'md'

interface Props {
  variant?: BadgeVariant
  size?: BadgeSize
  label?: string
  dot?: boolean
  icon?: string
}

const props = withDefaults(defineProps<Props>(), {
  variant: 'neutral',
  size: 'md',
  label: '',
  dot: false,
  icon: '',
})

const sizeClasses: Record<BadgeSize, string> = {
  sm: 'text-xs px-2 py-0 gap-2',
  md: 'text-xs px-4 py-2 gap-2',
}

const dotSizeClasses: Record<BadgeSize, string> = {
  sm: 'w-1.5 h-1.5',
  md: 'w-2 h-2',
}

const variantClasses: Record<BadgeVariant, string> = {
  primary: 'bg-primary-surface text-primary dark:bg-primary/20 dark:text-neutral-100 border border-primary/20',
  success: 'bg-emerald-50 text-emerald-700 border border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-400 dark:border-emerald-800',
  warning: 'bg-amber-50 text-amber-700 border border-amber-200 dark:bg-amber-950/40 dark:text-amber-400 dark:border-amber-800',
  danger: 'bg-rose-50 text-rose-700 border border-rose-200 dark:bg-rose-950/40 dark:text-rose-400 dark:border-rose-800',
  neutral: 'bg-neutral-100 text-neutral-700 border border-neutral-200 dark:bg-neutral-800 dark:text-neutral-300 dark:border-neutral-700',
}

const dotColorClasses: Record<BadgeVariant, string> = {
  primary: 'bg-primary',
  success: 'bg-emerald-500',
  warning: 'bg-amber-500',
  danger: 'bg-rose-500',
  neutral: 'bg-neutral-400',
}
</script>

