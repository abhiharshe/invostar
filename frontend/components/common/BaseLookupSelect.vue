<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowReactive, watch } from 'vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import { useLookup, useLookupApi, type LookupFilters, type LookupOption, type LookupResource } from '~/composables/useLookup'

/**
 * The dropdown for anything that lives in a table: searched on the server and loaded page by page.
 * Use BaseSelect only for fixed choices.
 */
const props = withDefaults(defineProps<{
  modelValue?: string | number | null
  resource: LookupResource
  /** Narrows the list, e.g. { vendor_id } or { exclude: id }. */
  filters?: LookupFilters
  /** Which field the form stores. */
  valueField?: 'id' | 'code'
  /** Fixed choices shown above the records, e.g. { value: '', label: 'All Categories' }. */
  staticOptions?: SelectOption[]
  /** Replaces the second line of an option. */
  describe?: (option: LookupOption) => string | undefined
  /** Shown when the stored value cannot be resolved. */
  fallbackLabel?: string
  label?: string
  placeholder?: string
  error?: string
  disabled?: boolean
  required?: boolean
}>(), { valueField: 'id' })

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  /** The whole record behind the choice; undefined for a static option. */
  (e: 'select', option: LookupOption | undefined): void
}>()

const lookup = useLookup(props.resource, () => props.filters ?? {})
const { list } = useLookupApi()
const query = ref('')
const seen = shallowReactive(new Map<string, LookupOption>())

const valueOf = (o: LookupOption) => (props.valueField === 'code' ? o.code ?? '' : o.id)
const value = computed(() => String(props.modelValue ?? ''))

const options = computed<SelectOption[]>(() => {
  const q = query.value.trim().toLowerCase()
  return [
    ...(props.staticOptions ?? []).filter(o => !q || o.label.toLowerCase().includes(q)),
    ...lookup.options.value.map(o => ({
      value: valueOf(o),
      label: o.label,
      sublabel: props.describe?.(o) ?? o.sublabel,
    })),
  ]
})

const selectedLabel = computed(() =>
  props.staticOptions?.find(o => String(o.value) === value.value)?.label
  ?? seen.get(value.value)?.label
  ?? (value.value ? props.fallbackLabel : undefined))

watch(lookup.options, (loaded) => {
  for (const o of loaded) seen.set(valueOf(o), o)
})

// A form can open on a record that is not on the first page, or that is no longer active.
watch(value, async (current) => {
  if (!current || seen.has(current) || props.staticOptions?.some(o => String(o.value) === current)) return
  const [found] = await list(props.resource, props.valueField === 'code' ? { codes: current } : { ids: current })
  if (found) seen.set(current, found)
}, { immediate: true })

function onOpen() {
  query.value = ''
  lookup.open()
}

function onSearch(text: string) {
  query.value = text
  lookup.search(text)
}

function onChoose(chosen: string | number) {
  emit('update:modelValue', String(chosen))
  emit('select', seen.get(String(chosen)))
}

onBeforeUnmount(lookup.dispose)
</script>

<template>
  <div class="relative w-full">
    <BaseSelect
      :model-value="value"
      :label="label"
      :placeholder="placeholder"
      :options="options"
      :selected-label="selectedLabel"
      :error="error"
      :disabled="disabled"
      :required="required"
      :loading="lookup.loading.value"
      :load-error="lookup.error.value"
      :has-more="lookup.hasMore.value"
      remote
      @open="onOpen"
      @search="onSearch"
      @load-more="lookup.loadMore"
      @update:model-value="onChoose"
    />
    <!-- Keeps the browser's "fill in this field" check that a native required select had. -->
    <input
      v-if="required && !disabled"
      :value="value"
      required
      tabindex="-1"
      aria-hidden="true"
      class="absolute bottom-0 left-0 h-0 w-full opacity-0 pointer-events-none"
      @input.prevent
    >
  </div>
</template>
