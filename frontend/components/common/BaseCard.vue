<template>
  <div
    :class="[
      'rounded-lg border bg-white shadow-xs dark:bg-neutral-900',
      'border-neutral-200 dark:border-neutral-800',
      padded ? 'p-6' : 'p-0',
      customClass,
    ]"
  >
    <div
      v-if="$slots.header || title"
      :class="[
        'flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800',
        padded ? 'pb-4 mb-6' : 'p-6',
      ]"
    >
      <slot name="header">
        <div>
          <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
            {{ title }}
          </h3>
          <p v-if="subtitle" class="text-sm font-normal text-neutral-500 dark:text-neutral-400 mt-2">
            {{ subtitle }}
          </p>
        </div>
        <div v-if="$slots.actions" class="flex items-center gap-2">
          <slot name="actions" />
        </div>
      </slot>
    </div>

    <div>
      <slot />
    </div>

    <div
      v-if="$slots.footer"
      :class="[
        'border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between',
        padded ? 'pt-4 mt-6' : 'p-6',
      ]"
    >
      <slot name="footer" />
    </div>
  </div>
</template>

<script setup lang="ts">
interface Props {
  title?: string
  subtitle?: string
  padded?: boolean
  customClass?: string
}

withDefaults(defineProps<Props>(), {
  title: '',
  subtitle: '',
  padded: true,
  customClass: '',
})
</script>

