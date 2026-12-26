<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Variants"
    :subtitle="product?.name"
    size="full"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div v-if="isLoading" class="py-4">
      <BaseSkeleton variant="table-row" :count="3" />
    </div>

    <div v-else-if="product" class="space-y-6">
      <p v-if="error" role="alert" class="p-4 rounded-md border border-rose-200 dark:border-rose-900/50 bg-rose-50 dark:bg-rose-950/30 text-xs text-rose-700 dark:text-rose-300">
        {{ error }}
      </p>

      <section class="space-y-2">
        <h4 class="text-xs font-semibold text-neutral-800 dark:text-neutral-200">Existing variants</h4>
        <div
          v-for="row in rows"
          :key="row.id"
          class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 space-y-4"
          data-testid="variant-row"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-medium text-neutral-900 dark:text-neutral-100">{{ row.name }}</span>
            <BaseBadge :variant="row.inactive ? 'neutral' : 'success'" size="sm">
              {{ row.inactive ? 'Inactive' : `${row.stock} in stock` }}
            </BaseBadge>
          </div>
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
            <BaseInput v-model="row.sku" label="SKU" :disabled="!canEdit" />
            <BaseInput v-model="row.retail" type="number" :label="withCurrency('Retail')" :disabled="!canEdit" />
            <BaseInput v-model="row.cost" type="number" :label="withCurrency('Cost')" :disabled="!canEdit" />
            <BaseInput v-model="row.barcodes" label="Barcodes (comma separated)" :disabled="!canEdit" />
          </div>
          <div class="flex items-center justify-end gap-2">
            <BaseButton v-if="!row.inactive && canDelete" variant="ghost" size="sm" icon="ri-forbid-line" :disabled="isSaving" @click="toDeactivate = row">
              Deactivate
            </BaseButton>
            <BaseButton v-if="row.inactive && canEdit" variant="ghost" size="sm" icon="ri-arrow-go-back-line" :disabled="isSaving" @click="reactivate(row)">
              Reactivate
            </BaseButton>
            <BaseButton v-if="canEdit" variant="outline" size="sm" icon="ri-save-line" :disabled="isSaving" @click="saveRow(row)">
              Save
            </BaseButton>
          </div>
        </div>
      </section>

      <section v-if="canCreate" class="space-y-4">
        <div>
          <h4 class="text-xs font-semibold text-neutral-800 dark:text-neutral-200">Add combinations</h4>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
            Name each option and list its values, for example Colour: Red, Blue and Size: S, M, L.
          </p>
        </div>

        <div v-for="(option, idx) in options" :key="idx" class="flex items-end gap-2">
          <BaseInput v-model="option.name" label="Option" placeholder="e.g. Size" />
          <BaseInput v-model="option.values" label="Values (comma separated)" placeholder="e.g. S, M, L" />
          <BaseButton v-if="options.length > 1" variant="ghost" size="sm" icon="ri-delete-bin-line" aria-label="Remove option" @click="options.splice(idx, 1)" />
        </div>
        <BaseButton v-if="options.length < 3" variant="ghost" size="sm" icon="ri-add-line" @click="options.push({ name: '', values: '' })">
          Add option
        </BaseButton>

        <div class="grid grid-cols-3 gap-4">
          <BaseInput v-model="defaults.retail" type="number" :label="withCurrency('Retail price')" />
          <BaseInput v-model="defaults.wholesale" type="number" :label="withCurrency('Wholesale')" />
          <BaseInput v-model="defaults.cost" type="number" :label="withCurrency('Cost price')" />
        </div>

        <p v-if="drafts.length > MAX_VARIANTS" class="text-xs text-rose-700 dark:text-rose-300">
          {{ drafts.length }} combinations is more than the {{ MAX_VARIANTS }} that can be added at once.
        </p>
        <div v-else-if="drafts.length" class="space-y-2">
          <div
            v-for="draft in drafts"
            :key="draft.key"
            class="grid grid-cols-2 sm:grid-cols-4 gap-2 items-end"
            data-testid="variant-draft"
          >
            <span class="text-sm font-medium text-neutral-900 dark:text-neutral-100 py-2">{{ draft.name }}</span>
            <BaseInput v-model="draft.sku" label="SKU" />
            <BaseInput v-model="draft.retail" type="number" :label="withCurrency('Retail')" :placeholder="defaults.retail" />
            <BaseInput v-model="draft.barcode" label="Barcode" placeholder="Optional" />
          </div>
          <BaseCheckbox
            v-if="hasDefaultVariant"
            v-model="replaceDefault"
            label="Deactivate the Standard variant"
            hint="Kept if it still has stock"
          />
          <p class="text-xs text-neutral-500 dark:text-neutral-400">
            New variants start with no stock. Add it with a stock adjustment or a goods receipt.
          </p>
          <div class="flex justify-end">
            <BaseButton variant="primary" size="sm" icon="ri-add-line" :loading="isSaving" @click="createVariants">
              Add {{ drafts.length }} {{ drafts.length === 1 ? 'variant' : 'variants' }}
            </BaseButton>
          </div>
        </div>
      </section>
    </div>

    <p v-else role="alert" class="text-xs text-rose-700 dark:text-rose-300">{{ error }}</p>

    <BaseConfirmDialog
      :model-value="!!toDeactivate"
      title="Deactivate variant"
      :message="`Stop selling ${toDeactivate?.name}? Past sales keep it, and you can reactivate it later.`"
      confirm-text="Deactivate"
      :loading="isSaving"
      @update:model-value="toDeactivate = null"
      @confirm="deactivate"
    />
  </BaseDrawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCheckbox from '~/components/common/BaseCheckbox.vue'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import { useApi } from '~/composables/useApi'
import { usePermissions } from '~/composables/usePermissions'
import { useToast } from '~/composables/useToast'
import { useBrandingStore } from '~/stores/branding'
import { buildCombinations, combinationKey, suggestSku, type VariantOption } from '~/utils/variants'

interface ApiVariant {
  id: string
  sku: string
  variant_name: string
  retail_price: string
  wholesale_price: string
  cost_price: string
  attributes?: Record<string, string>
  barcodes?: string[]
  stock_on_hand: string
  inactive: boolean
}
interface ApiProduct {
  id: string
  name: string
  variants: ApiVariant[]
}
interface Row {
  id: string
  name: string
  sku: string
  retail: string
  cost: string
  barcodes: string
  stock: string
  inactive: boolean
}
interface Draft {
  key: string
  name: string
  attributes: Record<string, string>
  sku: string
  retail: string
  barcode: string
}

const MAX_VARIANTS = 100

const props = defineProps<{ modelValue: boolean; productId: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', open: boolean): void; (e: 'changed'): void }>()

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const withCurrency = useBrandingStore().withCurrency
const canCreate = computed(() => can('catalog:product:create'))
const canEdit = computed(() => can('catalog:product:edit'))
const canDelete = computed(() => can('catalog:product:delete'))

const product = ref<ApiProduct | null>(null)
const rows = ref<Row[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const error = ref('')
const toDeactivate = ref<Row | null>(null)

const options = ref<VariantOption[]>([])
const defaults = ref({ retail: '0', wholesale: '0', cost: '0' })
const drafts = ref<Draft[]>([])
const replaceDefault = ref(true)

const hasDefaultVariant = computed(() =>
  !!product.value?.variants.some((v) => !v.inactive && v.variant_name === 'Standard' && !combinationKey(v.attributes)),
)

function show(p: ApiProduct) {
  product.value = p
  rows.value = p.variants.map((v) => ({
    id: v.id,
    name: v.variant_name,
    sku: v.sku,
    retail: String(Number(v.retail_price)),
    cost: String(Number(v.cost_price)),
    barcodes: (v.barcodes ?? []).join(', '),
    stock: v.stock_on_hand,
    inactive: v.inactive,
  }))
}

watch(
  () => [props.modelValue, props.productId] as const,
  async ([open, id]) => {
    if (!open || !id) return
    product.value = null
    error.value = ''
    options.value = [{ name: '', values: '' }]
    drafts.value = []
    replaceDefault.value = true
    isLoading.value = true
    const res = await api.get<ApiProduct>(`/catalog/products/${id}`)
    isLoading.value = false
    if (!res.success || !res.data) {
      error.value = res.error?.message || 'Could not load the product'
      return
    }
    show(res.data)
    const first = res.data.variants[0]
    defaults.value = {
      retail: String(Number(first?.retail_price ?? 0)),
      wholesale: String(Number(first?.wholesale_price ?? 0)),
      cost: String(Number(first?.cost_price ?? 0)),
    }
  },
  { immediate: true },
)

// Rebuild the preview from the options, keeping what was typed and leaving out existing combinations.
watch(
  [options, product],
  () => {
    const existing = new Set((product.value?.variants ?? []).map((v) => combinationKey(v.attributes)))
    const typed = new Map(drafts.value.map((d) => [d.key, d]))
    const base =
      product.value?.variants.find((v) => v.variant_name === 'Standard')?.sku ??
      product.value?.variants[0]?.sku.split('-')[0] ??
      ''
    drafts.value = buildCombinations(options.value)
      .map((c) => {
        const key = combinationKey(c.attributes)
        return typed.get(key) ?? { key, name: c.name, attributes: c.attributes, sku: suggestSku(base, c), retail: '', barcode: '' }
      })
      .filter((d) => !existing.has(d.key))
  },
  { deep: true },
)

async function apply(request: Promise<{ success: boolean; data?: ApiProduct; error?: { message?: string } }>, done: string) {
  isSaving.value = true
  error.value = ''
  const res = await request
  isSaving.value = false
  if (!res.success || !res.data) {
    error.value = res.error?.message || 'Could not save'
    return false
  }
  show(res.data)
  toast.success(done)
  emit('changed')
  return true
}

const variantUrl = (id: string) => `/catalog/products/${props.productId}/variants/${id}`

function saveRow(row: Row) {
  return apply(
    api.put<ApiProduct>(variantUrl(row.id), {
      sku: row.sku,
      retail_price: String(row.retail || '0'),
      cost_price: String(row.cost || '0'),
      barcodes: row.barcodes.split(',').map((b) => b.trim()).filter(Boolean),
    }),
    `Saved ${row.name}.`,
  )
}

function reactivate(row: Row) {
  return apply(api.put<ApiProduct>(variantUrl(row.id), { is_active: true }), `${row.name} is on sale again.`)
}

async function deactivate() {
  const row = toDeactivate.value
  if (!row) return
  await apply(api.delete<ApiProduct>(variantUrl(row.id)), `${row.name} deactivated.`)
  toDeactivate.value = null
}

async function createVariants() {
  const variants = drafts.value.map((d) => ({
    sku: d.sku,
    variant_name: d.name,
    attributes: d.attributes,
    retail_price: String(d.retail || defaults.value.retail || '0'),
    wholesale_price: String(defaults.value.wholesale || '0'),
    cost_price: String(defaults.value.cost || '0'),
    barcode: d.barcode,
  }))
  const ok = await apply(
    api.post<ApiProduct>(`/catalog/products/${props.productId}/variants`, {
      variants,
      replace_default: hasDefaultVariant.value && replaceDefault.value,
    }),
    `Added ${variants.length} ${variants.length === 1 ? 'variant' : 'variants'}.`,
  )
  if (ok) options.value = [{ name: '', values: '' }]
}
</script>
