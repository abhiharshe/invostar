<template>
  <BaseModal v-model="open" title="Calculator" size="sm">
    <div class="space-y-4" data-testid="pos-calculator">
      <div class="rounded-md border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-950 p-4 text-right font-mono">
        <p class="h-4 text-xs text-neutral-500 dark:text-neutral-400">{{ pending }}</p>
        <output class="block text-2xl font-semibold text-neutral-900 dark:text-neutral-100 break-all" data-testid="calculator-display">
          {{ state.display }}
        </output>
      </div>

      <div class="grid grid-cols-4 gap-2">
        <BaseButton
          v-for="key in KEYS"
          :key="key.value"
          :variant="key.variant"
          class="h-12 font-mono"
          :class="key.value === '0' ? 'col-span-2' : ''"
          :aria-label="key.name"
          @click="tap(key.value)"
        >
          {{ key.label }}
        </BaseButton>
      </div>
    </div>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseModal from '~/components/common/BaseModal.vue'
import { initialState, press, type CalculatorState } from '~/utils/calculator'

const open = defineModel<boolean>({ default: false })
const state = ref<CalculatorState>(initialState())

interface Key { value: string; label: string; name: string; variant: 'primary' | 'secondary' | 'outline' }
const digit = (value: string): Key => ({ value, label: value, name: value, variant: 'outline' })
const action = (value: string, label: string, name: string): Key => ({ value, label, name, variant: 'secondary' })

const KEYS: Key[] = [
  action('C', 'C', 'Clear'), action('Backspace', '⌫', 'Delete last digit'), action('%', '%', 'Percent'), action('/', '÷', 'Divide'),
  digit('7'), digit('8'), digit('9'), action('*', '×', 'Multiply'),
  digit('4'), digit('5'), digit('6'), action('-', '−', 'Subtract'),
  digit('1'), digit('2'), digit('3'), action('+', '+', 'Add'),
  digit('0'), digit('.'), { value: '=', label: '=', name: 'Equals', variant: 'primary' },
]

const SYMBOLS = { '+': '+', '-': '−', '*': '×', '/': '÷' }
const pending = computed(() => (state.value.operator ? `${state.value.total} ${SYMBOLS[state.value.operator]}` : ''))

function tap(key: string): void {
  state.value = press(state.value, key)
}

// Capture phase, so keys meant for the calculator never reach the search box or POS hotkeys.
function handleKey(e: KeyboardEvent): void {
  if (!open.value || e.ctrlKey || e.metaKey || e.altKey) return
  if (e.key === 'Escape') open.value = false
  else {
    const key = e.key === 'Enter' ? '=' : e.key === ',' ? '.' : e.key === 'Delete' || e.key === 'c' ? 'C' : e.key
    if (!KEYS.some((k) => k.value === key)) return
    tap(key)
  }
  e.preventDefault()
  e.stopPropagation()
}

watch(open, (isOpen) => {
  if (isOpen) state.value = initialState()
})

onMounted(() => window.addEventListener('keydown', handleKey, true))
onUnmounted(() => window.removeEventListener('keydown', handleKey, true))
</script>
