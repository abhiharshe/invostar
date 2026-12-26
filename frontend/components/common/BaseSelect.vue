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
}>()

const isOpen = ref(false)
const searchQuery = ref('')
const selectRef = ref<HTMLElement | null>(null)

const selectedOption = computed(() => {
  return props.options.find(opt => opt.value === props.modelValue)
})

const filteredOptions = computed(() => {
  if (!props.searchable || !searchQuery.value.trim()) {
    return props.options
  }
  const q = searchQuery.value.toLowerCase()
  return props.options.filter(opt =>
    opt.label.toLowerCase().includes(q) || (opt.sublabel && opt.sublabel.toLowerCase().includes(q))
  )
})

function toggleDropdown() {
  if (props.disabled) return
  isOpen.value = !isOpen.value
  if (isOpen.value) {
    searchQuery.value = ''
  }
}

function selectOption(opt: SelectOption) {
  emit('update:modelValue', opt.value)
  isOpen.value = false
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
  }
})

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('click', handleClickOutside)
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
      type="button"
      :disabled="disabled"
      class="w-full flex items-center justify-between text-left text-sm font-normal bg-white dark:bg-neutral-900 border rounded-md px-4 py-2 transition-colors cursor-pointer disabled:bg-neutral-100 dark:disabled:bg-neutral-800 disabled:cursor-not-allowed focus:outline-none focus:ring-2 focus:ring-primary"
      :class="[
        error ? 'border-red-500 focus:ring-red-500' : 'border-neutral-300 dark:border-neutral-700 focus:border-primary',
      ]"
      @click="toggleDropdown"
    >
      <span v-if="selectedOption" class="text-neutral-900 dark:text-neutral-100 truncate">
        {{ selectedOption.label }}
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
      class="absolute z-50 top-full left-0 right-0 mt-2 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-md shadow-lg overflow-hidden flex flex-col"
    >
      <!-- Search input -->
      <div v-if="searchable" class="p-2 border-b border-neutral-200 dark:border-neutral-800 flex items-center gap-2">
        <i class="ri-search-line text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Search..."
          class="w-full text-xs bg-transparent text-neutral-900 dark:text-neutral-100 focus:outline-none placeholder:text-neutral-400"
          @input="$emit('search', searchQuery)"
        >
      </div>

      <!-- Options list -->
      <div class="max-h-56 overflow-y-auto p-2 flex flex-col gap-2">
        <div v-if="loading" class="flex items-center justify-center p-4 text-xs text-neutral-500 gap-2">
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
          v-for="opt in filteredOptions"
          :key="opt.value"
          type="button"
          class="w-full text-left px-4 py-2 rounded text-xs flex flex-col transition-colors cursor-pointer"
          :class="[
            opt.value === modelValue
              ? 'bg-primary-surface dark:bg-neutral-800 text-primary font-medium'
              : 'hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-800 dark:text-neutral-200',
          ]"
          @click="selectOption(opt)"
        >
          <span>{{ opt.label }}</span>
          <span v-if="opt.sublabel" class="text-neutral-400 text-[10px]">{{ opt.sublabel }}</span>
        </button>
      </div>
    </div>

    <!-- Error message -->
    <p v-if="error" class="text-xs text-red-500 font-normal">
      {{ error }}
    </p>
  </div>
</template>

