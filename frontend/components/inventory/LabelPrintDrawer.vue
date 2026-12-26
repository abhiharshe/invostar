<template>
  <BaseDrawer
    :model-value="!!items"
    title="Print Labels"
    subtitle="50 x 25 mm barcode labels"
    size="xl"
    @update:model-value="emit('close')"
  >
    <div class="grid grid-cols-2 gap-4">
      <BaseSelect v-model="paper" label="Paper" :options="paperOptions" :searchable="false" />
      <BaseInput v-if="paper === 'a4'" v-model="start" type="number" label="Start at position" :hint="`1 to ${A4_PER_PAGE}`" />
    </div>
    <p class="text-xs text-neutral-500 dark:text-neutral-400">
      {{ paper === 'a4'
        ? `A4 sheet of ${A4_COLUMNS} x ${A4_ROWS} labels. Positions count left to right, then down.`
        : 'One label per page. Choose the label printer and its 50 x 25 mm stock in the print window.' }}
      Print at 100% scale with no margins.
    </p>

    <div class="flex items-end gap-2">
      <BaseInput v-model="setAll" type="number" label="Set every quantity to" />
      <BaseButton variant="outline" size="md" class="shrink-0 whitespace-nowrap" @click="applyToAll">Set All</BaseButton>
      <BaseButton variant="outline" size="md" class="shrink-0 whitespace-nowrap" @click="matchStock">Match Stock</BaseButton>
    </div>

    <ul class="space-y-2">
      <li
        v-for="item in items ?? []"
        :key="item.id"
        class="flex flex-wrap items-center justify-between gap-4 p-4 rounded-lg border border-neutral-200 dark:border-neutral-800"
        data-testid="label-row"
      >
        <BarcodeLabel :item="item" />
        <div class="w-32">
          <BaseInput v-model="quantities[item.id]" type="number" label="Quantity" />
        </div>
      </li>
    </ul>

    <Teleport to="body">
      <div v-if="pages.length" data-print-area class="hidden print:block">
        <component :is="'style'">@page { size: {{ paper === 'a4' ? 'A4' : '50mm 25mm' }}; margin: 0 }</component>
        <div
          v-for="(page, p) in pages"
          :key="`${paper}-${p}`"
          :class="paper === 'a4' ? 'grid content-start' : ''"
          :style="[
            paper === 'a4' ? { width: '210mm', height: '296mm', padding: '11mm 5mm', gridTemplateColumns: `repeat(${A4_COLUMNS}, 50mm)`, gridAutoRows: '25mm' } : {},
            p < pages.length - 1 ? { breakAfter: 'page' } : {},
          ]"
        >
          <template v-for="(item, i) in page" :key="i">
            <BarcodeLabel v-if="item" :item="item" />
            <div v-else />
          </template>
        </div>
      </div>
    </Teleport>

    <template #footer>
      <span class="mr-auto text-xs text-neutral-600 dark:text-neutral-400" data-testid="label-total">
        <template v-if="labels.length > MAX_LABELS">{{ labels.length }} labels is more than the {{ MAX_LABELS }} allowed per print.</template>
        <template v-else>{{ labels.length }} {{ labels.length === 1 ? 'label' : 'labels' }}, {{ pages.length }} {{ pages.length === 1 ? 'page' : 'pages' }}</template>
      </span>
      <BaseButton variant="outline" size="sm" @click="emit('close')">Close</BaseButton>
      <BaseButton variant="primary" size="sm" icon="ri-printer-line" :disabled="!pages.length" @click="print">Print</BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect from '~/components/common/BaseSelect.vue'
import BarcodeLabel from '~/components/inventory/BarcodeLabel.vue'
import {
  A4_COLUMNS, A4_PER_PAGE, A4_ROWS, MAX_LABELS,
  expandLabels, labelQuantity, paginateLabels, type LabelItem,
} from '~/utils/labels'

const props = defineProps<{ items: LabelItem[] | null }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const paperOptions = [
  { value: 'thermal', label: 'Thermal label roll' },
  { value: 'a4', label: 'A4 sticker sheet' },
]
const paper = ref('thermal')
const start = ref('1')
const setAll = ref('1')
const quantities = ref<Record<string, string>>({})

watch(
  () => props.items,
  (items) => {
    quantities.value = Object.fromEntries((items ?? []).map((item) => [item.id, '1']))
    start.value = '1'
    setAll.value = '1'
  },
  { immediate: true },
)

const labels = computed(() => expandLabels(props.items ?? [], quantities.value))
const pages = computed(() => {
  if (labels.value.length > MAX_LABELS) return []
  if (paper.value === 'thermal') return paginateLabels(labels.value, 1)
  const skip = Math.min(Math.max(labelQuantity(start.value), 1), A4_PER_PAGE) - 1
  return paginateLabels(labels.value, A4_PER_PAGE, skip)
})

function applyToAll() {
  for (const item of props.items ?? []) quantities.value[item.id] = String(labelQuantity(setAll.value))
}

function matchStock() {
  for (const item of props.items ?? []) quantities.value[item.id] = String(labelQuantity(item.stock))
}

function print() {
  window.print()
}
</script>
