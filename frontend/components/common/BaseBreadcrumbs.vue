<template>
  <nav aria-label="Breadcrumb" class="flex items-center text-xs font-normal">
    <ol class="flex items-center gap-2">
      <li>
        <NuxtLink
          to="/"
          class="flex items-center text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 transition-colors"
        >
          <i class="ri-home-4-line text-sm" />
          <span class="sr-only">Home</span>
        </NuxtLink>
      </li>

      <li v-for="(item, idx) in items" :key="idx" class="flex items-center gap-2">
        <i class="ri-arrow-right-s-line text-neutral-300 dark:text-neutral-600 text-sm" />
        <NuxtLink
          v-if="item.to && idx < items.length - 1"
          :to="item.to"
          class="text-neutral-500 hover:text-neutral-700 dark:text-neutral-400 dark:hover:text-neutral-200 transition-colors flex items-center gap-2"
        >
          <i v-if="item.icon" :class="[item.icon, 'text-xs']" />
          <span>{{ item.label }}</span>
        </NuxtLink>
        <span
          v-else
          class="font-medium text-neutral-800 dark:text-neutral-200 flex items-center gap-2"
          aria-current="page"
        >
          <i v-if="item.icon" :class="[item.icon, 'text-xs']" />
          <span>{{ item.label }}</span>
        </span>
      </li>
    </ol>
  </nav>
</template>

<script setup lang="ts">
export interface BreadcrumbItem {
  label: string
  to?: string
  icon?: string
}

interface Props {
  items?: BreadcrumbItem[]
}

withDefaults(defineProps<Props>(), {
  items: () => [],
})
</script>

