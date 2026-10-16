<template>
  <div class="mb-6 space-y-2">
    <!-- Breadcrumbs row -->
    <div v-if="breadcrumbs?.length || $slots.breadcrumbs">
      <slot name="breadcrumbs">
        <BaseBreadcrumbs :items="breadcrumbs" />
      </slot>
    </div>

    <!-- Title and Actions row -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
      <div class="space-y-0">
        <h1 class="text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
          <slot name="title">{{ title }}</slot>
        </h1>
        <p v-if="subtitle || $slots.subtitle" class="text-sm font-normal text-neutral-500 dark:text-neutral-400">
          <slot name="subtitle">{{ subtitle }}</slot>
        </p>
      </div>

      <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2">
        <slot name="actions" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import BaseBreadcrumbs, { type BreadcrumbItem } from './BaseBreadcrumbs.vue'

interface Props {
  title?: string
  subtitle?: string
  breadcrumbs?: BreadcrumbItem[]
}

withDefaults(defineProps<Props>(), {
  title: '',
  subtitle: '',
  breadcrumbs: undefined,
})
</script>

