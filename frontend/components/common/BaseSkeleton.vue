<template>
  <div class="space-y-2">
    <!-- Table Row Skeleton -->
    <template v-if="variant === 'table-row'">
      <div
        v-for="i in count"
        :key="i"
        class="flex items-center gap-4 py-4 border-b border-neutral-200 dark:border-neutral-800 animate-pulse"
      >
        <div class="h-4 w-4 rounded-sm bg-neutral-200 dark:bg-neutral-800" />
        <div class="h-4 w-32 rounded bg-neutral-200 dark:bg-neutral-800" />
        <div class="h-4 flex-1 rounded bg-neutral-200 dark:bg-neutral-800" />
        <div class="h-4 w-20 rounded bg-neutral-200 dark:bg-neutral-800" />
        <div class="h-4 w-16 rounded bg-neutral-200 dark:bg-neutral-800" />
      </div>
    </template>

    <!-- Card Skeleton -->
    <template v-else-if="variant === 'card'">
      <div
        v-for="i in count"
        :key="i"
        class="rounded-lg border border-neutral-200 p-6 dark:border-neutral-800 animate-pulse space-y-4"
      >
        <div class="flex items-center justify-between">
          <div class="h-4 w-28 rounded bg-neutral-200 dark:bg-neutral-800" />
          <div class="h-6 w-6 rounded-full bg-neutral-200 dark:bg-neutral-800" />
        </div>
        <div class="h-8 w-44 rounded bg-neutral-200 dark:bg-neutral-800" />
        <div class="h-4 w-24 rounded bg-neutral-200 dark:bg-neutral-800" />
      </div>
    </template>

    <!-- Circular Skeleton -->
    <template v-else-if="variant === 'circular'">
      <div
        :class="[
          'rounded-full bg-neutral-200 dark:bg-neutral-800 animate-pulse',
          sizeClass,
        ]"
      />
    </template>

    <!-- Text / Rectangular Skeleton Default -->
    <template v-else>
      <div
        v-for="i in count"
        :key="i"
        :class="[
          'bg-neutral-200 dark:bg-neutral-800 animate-pulse rounded',
          heightClass,
          widthClass,
        ]"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
type SkeletonVariant = 'text' | 'rectangular' | 'circular' | 'card' | 'table-row'

interface Props {
  variant?: SkeletonVariant
  count?: number
  heightClass?: string
  widthClass?: string
  sizeClass?: string
}

withDefaults(defineProps<Props>(), {
  variant: 'text',
  count: 1,
  heightClass: 'h-4',
  widthClass: 'w-full',
  sizeClass: 'w-10 h-10',
})
</script>

