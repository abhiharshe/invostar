<template>
  <div class="rounded-lg border border-neutral-200 dark:border-neutral-800 divide-y divide-neutral-200 dark:divide-neutral-800 bg-white dark:bg-neutral-900">
    <div
      v-for="item in items"
      :key="item.id"
      class="overflow-hidden"
    >
      <button
        type="button"
        :disabled="item.disabled"
        :class="[
          'w-full flex items-center justify-between p-4 text-left transition-colors',
          isOpen(item.id)
            ? 'bg-neutral-50 dark:bg-neutral-800/40 text-primary dark:text-neutral-100 font-medium'
            : 'text-neutral-900 dark:text-neutral-100 font-normal hover:bg-neutral-50 dark:hover:bg-neutral-800/20',
          item.disabled ? 'opacity-50 cursor-not-allowed' : 'cursor-pointer',
        ]"
        @click="toggle(item.id)"
      >
        <div class="flex items-center gap-2">
          <i v-if="item.icon" :class="[item.icon, 'text-base text-neutral-500 dark:text-neutral-400']" />
          <span class="text-sm">{{ item.title }}</span>
        </div>
        <i
          :class="[
            'ri-arrow-down-s-line text-lg text-neutral-400 transition-transform duration-200',
            isOpen(item.id) ? 'rotate-180 text-primary' : '',
          ]"
        />
      </button>

      <div
        v-show="isOpen(item.id)"
        class="p-4 text-sm font-normal text-neutral-600 dark:text-neutral-400 border-t border-neutral-100 dark:border-neutral-800/60"
      >
        <slot :name="`content-${item.id}`" :item="item">
          {{ item.content }}
        </slot>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

export interface AccordionItem {
  id: string | number
  title: string
  content?: string
  icon?: string
  disabled?: boolean
}

interface Props {
  items: AccordionItem[]
  multiple?: boolean
  defaultOpen?: (string | number)[]
}

const props = withDefaults(defineProps<Props>(), {
  items: () => [],
  multiple: false,
  defaultOpen: () => [],
})

const openIds = ref<(string | number)[]>([...props.defaultOpen])

function isOpen(id: string | number): boolean {
  return openIds.value.includes(id)
}

function toggle(id: string | number) {
  const index = openIds.value.indexOf(id)
  if (index > -1) {
    openIds.value.splice(index, 1)
  } else {
    if (props.multiple) {
      openIds.value.push(id)
    } else {
      openIds.value = [id]
    }
  }
}
</script>

