<template>
  <div ref="containerRef" class="relative inline-block text-left">
    <!-- Trigger -->
    <div @click="toggle">
      <slot name="trigger" :is-open="isOpen">
        <button
          type="button"
          :class="[
            'inline-flex items-center justify-center rounded-md p-2 transition-colors cursor-pointer',
            'text-neutral-500 hover:text-neutral-800 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-200 dark:hover:bg-neutral-800',
            isOpen ? 'bg-neutral-100 dark:bg-neutral-800 text-neutral-800 dark:text-neutral-200' : '',
          ]"
          aria-haspopup="true"
          :aria-expanded="isOpen"
        >
          <i class="ri-more-2-fill text-base" />
        </button>
      </slot>
    </div>

    <!-- Dropdown Menu -->
    <Transition
      enter-active-class="transition duration-100 ease-out"
      enter-from-class="transform scale-95 opacity-0"
      enter-to-class="transform scale-100 opacity-100"
      leave-active-class="transition duration-75 ease-in"
      leave-from-class="transform scale-100 opacity-100"
      leave-to-class="transform scale-95 opacity-0"
    >
      <div
        v-if="isOpen"
        :class="[
          'absolute z-50 mt-2 min-w-44 rounded-lg border bg-white shadow-lg dark:bg-neutral-900 border-neutral-200 dark:border-neutral-800 p-2 divide-y divide-neutral-100 dark:divide-neutral-800',
          align === 'right' ? 'right-0 origin-top-right' : 'left-0 origin-top-left',
        ]"
      >
        <slot :close="close">
          <div class="py-0">
            <template v-for="(item, idx) in items" :key="idx">
              <div v-if="item.divider" class="my-2 border-t border-neutral-200 dark:border-neutral-800" />
              <button
                v-else
                type="button"
                :disabled="item.disabled"
                :class="[
                  'w-full flex items-center gap-2 rounded-md px-4 py-2 text-xs font-normal text-left transition-colors cursor-pointer',
                  item.danger
                    ? 'text-rose-600 hover:bg-rose-50 dark:text-rose-400 dark:hover:bg-rose-950/30'
                    : 'text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 hover:text-neutral-900 dark:hover:text-neutral-100',
                  item.disabled ? 'opacity-50 cursor-not-allowed' : '',
                ]"
                @click="handleSelect(item)"
              >
                <i v-if="item.icon" :class="[item.icon, 'text-sm']" />
                <span>{{ item.label }}</span>
              </button>
            </template>
          </div>
        </slot>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'

export interface DropdownItem {
  label?: string
  icon?: string
  action?: () => void
  disabled?: boolean
  danger?: boolean
  divider?: boolean
}

interface Props {
  items?: DropdownItem[]
  align?: 'left' | 'right'
}

withDefaults(defineProps<Props>(), {
  items: () => [],
  align: 'right',
})

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)

function toggle() {
  isOpen.value = !isOpen.value
}

function close() {
  isOpen.value = false
}

function handleSelect(item: DropdownItem) {
  if (item.disabled) return
  if (item.action) {
    item.action()
  }
  close()
}

function handleClickOutside(e: MouseEvent) {
  if (containerRef.value && !containerRef.value.contains(e.target as Node)) {
    close()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

