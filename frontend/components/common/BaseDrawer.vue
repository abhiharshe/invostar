<template>
  <Teleport to="body">
    <div v-if="modelValue" class="fixed inset-0 z-50 overflow-hidden">
      <!-- Backdrop Transition -->
      <Transition
        enter-active-class="transition-opacity duration-300 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition-opacity duration-200 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
        appear
      >
        <div
          class="fixed inset-0 bg-neutral-900/40 backdrop-blur-xs cursor-pointer"
          @click="handleBackdropClick"
        />
      </Transition>

      <!-- Slide-Over Panel Container -->
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-6 sm:pl-10 pointer-events-none">
        <Transition
          enter-active-class="transform transition ease-out duration-300"
          enter-from-class="translate-x-full"
          enter-to-class="translate-x-0"
          leave-active-class="transform transition ease-in duration-200"
          leave-from-class="translate-x-0"
          leave-to-class="translate-x-full"
          appear
        >
          <div
            v-if="modelValue"
            :class="[
              'w-screen pointer-events-auto bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-2xl flex flex-col justify-between',
              sizeClasses[size],
            ]"
            role="dialog"
            aria-modal="true"
          >
            <!-- Drawer Header -->
            <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 p-6 shrink-0 bg-white dark:bg-neutral-900">
              <slot name="header">
                <div>
                  <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                    {{ title }}
                  </h3>
                  <p v-if="subtitle" class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-1">
                    {{ subtitle }}
                  </p>
                </div>
              </slot>
              <button
                v-if="closable"
                type="button"
                class="rounded-md p-2 text-neutral-400 hover:text-neutral-700 hover:bg-neutral-100 dark:hover:bg-neutral-800 dark:hover:text-neutral-200 transition-colors cursor-pointer"
                @click="close"
              >
                <i class="ri-close-line text-lg" />
              </button>
            </div>

            <!-- Drawer Body -->
            <div class="p-6 overflow-y-auto flex-1 space-y-4">
              <slot />
            </div>

            <!-- Drawer Footer -->
            <div
              v-if="$slots.footer"
              class="border-t border-neutral-200 dark:border-neutral-800 p-6 flex items-center justify-end gap-2 bg-neutral-50/50 dark:bg-neutral-950/30 shrink-0"
            >
              <slot name="footer" />
            </div>
          </div>
        </Transition>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'

export type DrawerSize = 'sm' | 'md' | 'lg' | 'xl' | '2xl' | 'full'

interface Props {
  modelValue?: boolean
  title?: string
  subtitle?: string
  size?: DrawerSize
  closable?: boolean
  closeOnBackdrop?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: false,
  title: '',
  subtitle: '',
  size: 'lg',
  closable: true,
  closeOnBackdrop: true,
})

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'close'): void
}>()

const sizeClasses: Record<DrawerSize, string> = {
  sm: 'max-w-sm',
  md: 'max-w-md',
  lg: 'max-w-lg',
  xl: 'max-w-xl',
  '2xl': 'max-w-2xl',
  full: 'max-w-4xl',
}

function close() {
  emit('update:modelValue', false)
  emit('close')
}

function handleBackdropClick() {
  if (props.closeOnBackdrop) {
    close()
  }
}

function handleKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.modelValue && props.closable) {
    close()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeyDown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeyDown)
})
</script>
