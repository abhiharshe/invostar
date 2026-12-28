<script setup lang="ts">
export interface SelectOption {
  value: string | number
  label: string
  sublabel?: string
}

interface Props {
  modelValue?: string | number | null
  label?: string
  placeholder?: string
  options?: SelectOption[]
  searchable?: boolean
  error?: string
  disabled?: boolean
  required?: boolean
  loading?: boolean
  /** The parent searches and pages on the server (see BaseLookupSelect). */
  remote?: boolean
  selectedLabel?: string
  hasMore?: boolean
  loadError?: string
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: null,
  placeholder: 'Select an option...',
  options: () => [],
  searchable: true,
  disabled: false,
  required: false,
  loading: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string | number): void
  (e: 'search', query: string): void
  (e: 'open'): void
  (e: 'load-more'): void
}>()

const isOpen = ref(false)
const searchQuery = ref('')
const selectRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)
const searchRef = ref<HTMLInputElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const activeIndex = ref(-1)
const menuStyle = ref<Record<string, string>>({})

const selectedOption = computed(() => {
  return props.options.find(opt => opt.value === props.modelValue)
})
const displayLabel = computed(() => props.selectedLabel ?? selectedOption.value?.label)

const filteredOptions = computed(() => {
  if (props.remote || !props.searchable || !searchQuery.value.trim()) {
    return props.options
  }
  const q = searchQuery.value.toLowerCase()
  return props.options.filter(opt =>
    opt.label.toLowerCase().includes(q) || (opt.sublabel && opt.sublabel.toLowerCase().includes(q))
  )
})

async function toggleDropdown() {
  if (props.disabled) return
  isOpen.value = !isOpen.value
  if (!isOpen.value) return
  searchQuery.value = ''
  activeIndex.value = -1
  emit('open')
  await nextTick()
  placeMenu()
  searchRef.value?.focus({ preventScroll: true })
}

function close() {
  isOpen.value = false
  triggerRef.value?.focus({ preventScroll: true })
}

// Fixed, so tables and drawers that clip their overflow cannot cut the menu off. A transformed
// ancestor shifts the origin of fixed elements, so measure where it is and subtract it.
function placeMenu() {
  const menu = menuRef.value
  if (!isOpen.value || !triggerRef.value || !menu) return
  const trigger = triggerRef.value.getBoundingClientRect()
  const below = window.innerHeight - trigger.bottom
  const top = below < menu.offsetHeight + 8 && trigger.top > below
    ? Math.max(8, trigger.top - menu.offsetHeight - 8)
    : trigger.bottom + 8
  const width = Math.min(Math.max(trigger.width, 256), window.innerWidth - 16)
  const left = Math.max(8, Math.min(trigger.left, window.innerWidth - width - 8))
  Object.assign(menu.style, { top: '0px', left: '0px' })
  const origin = menu.getBoundingClientRect()
  menuStyle.value = { top: `${top - origin.top}px`, left: `${left - origin.left}px`, width: `${width}px` }
  Object.assign(menu.style, menuStyle.value)
}

watch(() => [props.options.length, props.loading, searchQuery.value], async () => {
  if (!isOpen.value) return
  await nextTick()
  placeMenu()
})

function onSearchInput() {
  activeIndex.value = -1
  emit('search', searchQuery.value)
}

function moveActive(step: number) {
  const last = filteredOptions.value.length - 1
  activeIndex.value = Math.max(0, Math.min(last, activeIndex.value + step))
  nextTick(() => listRef.value?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' }))
}

function chooseActive() {
  // Right after typing the list may still hold the previous results.
  if (props.loading) return
  const opt = filteredOptions.value[Math.max(0, activeIndex.value)]
  if (opt) selectOption(opt)
}

function onListScroll(e: Event) {
  const el = e.target as HTMLElement
  if (props.hasMore && !props.loading && el.scrollHeight - el.scrollTop - el.clientHeight < 48) emit('load-more')
}

function selectOption(opt: SelectOption) {
  emit('update:modelValue', opt.value)
  close()
}

// Close dropdown on outside click
function handleClickOutside(e: MouseEvent) {
  if (selectRef.value && !selectRef.value.contains(e.target as Node)) {
    isOpen.value = false
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('click', handleClickOutside)
    window.addEventListener('resize', placeMenu)
    window.addEventListener('scroll', placeMenu, true)
  }
})

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('click', handleClickOutside)
    window.removeEventListener('resize', placeMenu)
    window.removeEventListener('scroll', placeMenu, true)
  }
})
</script>

<template>
  <div ref="selectRef" class="relative flex flex-col gap-2 w-full">
    <!-- Label -->
    <label
      v-if="label"
      class="text-xs font-medium text-neutral-700 dark:text-neutral-300"
    >
      {{ label }}
      <span v-if="required" class="text-red-500">*</span>
    </label>

    <!-- Trigger button -->
    <button
      ref="triggerRef"
      type="button"
      :disabled="disabled"
      aria-haspopup="listbox"
      :aria-expanded="isOpen"
      class="w-full flex items-center justify-between text-left text-sm font-normal bg-white dark:bg-neutral-900 border rounded-md px-4 py-2 transition-colors cursor-pointer disabled:bg-neutral-100 dark:disabled:bg-neutral-800 disabled:cursor-not-allowed focus:outline-none focus:ring-2 focus:ring-primary"
      :class="[
        error ? 'border-red-500 focus:ring-red-500' : 'border-neutral-300 dark:border-neutral-700 focus:border-primary',
      ]"
      @click="toggleDropdown"
    >
      <span v-if="displayLabel" class="text-neutral-900 dark:text-neutral-100 truncate">
        {{ displayLabel }}
      </span>
      <span v-else class="text-neutral-400 dark:text-neutral-500 truncate">
        {{ placeholder }}
      </span>

      <i
        class="text-neutral-400 dark:text-neutral-500 transition-transform"
        :class="isOpen ? 'ri-arrow-up-s-line' : 'ri-arrow-down-s-line'"
      />
    </button>

    <!-- Dropdown menu -->
    <div
      v-if="isOpen"
      ref="menuRef"
      :style="menuStyle"
      class="fixed z-50 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-md shadow-lg overflow-hidden flex flex-col"
      @keydown.esc.stop.prevent="close"
      @keydown.down.prevent="moveActive(1)"
      @keydown.up.prevent="moveActive(-1)"
    >
      <!-- Search input -->
      <div v-if="searchable" class="p-2 border-b border-neutral-200 dark:border-neutral-800 flex items-center gap-2">
        <i class="ri-search-line text-neutral-400" />
        <input
          ref="searchRef"
          v-model="searchQuery"
          type="text"
          placeholder="Search..."
          class="w-full text-xs bg-transparent text-neutral-900 dark:text-neutral-100 focus:outline-none placeholder:text-neutral-400"
          @input="onSearchInput"
          @keydown.enter.prevent="chooseActive"
        >
      </div>

      <!-- Options list -->
      <div ref="listRef" class="max-h-56 overflow-y-auto p-2 flex flex-col gap-2" role="listbox" @scroll="onListScroll">
        <div v-if="loadError" role="alert" class="p-4 text-xs text-center text-status-danger">{{ loadError }}</div>

        <div v-else-if="loading && filteredOptions.length === 0" class="flex items-center justify-center p-4 text-xs text-neutral-500 gap-2">
          <i class="ri-loader-4-line animate-spin" />
          <span>Loading options...</span>
        </div>

        <div
          v-else-if="filteredOptions.length === 0"
          class="p-4 text-xs text-center text-neutral-500"
        >
          No matching options found
        </div>

        <button
          v-for="(opt, index) in filteredOptions"
          :key="opt.value"
          type="button"
          role="option"
          :aria-selected="opt.value === modelValue"
          :data-active="index === activeIndex"
          class="w-full text-left px-4 py-2 rounded text-xs flex flex-col transition-colors cursor-pointer"
          :class="[
            opt.value === modelValue
              ? 'bg-primary-surface dark:bg-neutral-800 text-primary font-medium'
              : 'hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-800 dark:text-neutral-200',
            index === activeIndex ? 'ring-1 ring-inset ring-primary' : '',
          ]"
          @click="selectOption(opt)"
        >
          <span>{{ opt.label }}</span>
          <span v-if="opt.sublabel" class="text-neutral-400 text-xs">{{ opt.sublabel }}</span>
        </button>

        <button
          v-if="hasMore"
          type="button"
          class="w-full px-4 py-2 rounded text-xs text-center text-primary hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer"
          :disabled="loading"
          @click="$emit('load-more')"
        >
          {{ loading ? 'Loading more...' : 'Load more' }}
        </button>
      </div>
    </div>

    <!-- Error message -->
    <p v-if="error" class="text-xs text-red-500 font-normal">
      {{ error }}
    </p>
  </div>
</template>

