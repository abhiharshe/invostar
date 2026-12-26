<template>
  <div class="space-y-6">
    <BasePageHeader
      :title="product?.name || 'Product Variants'"
      :subtitle="product ? `${product.category_name || 'General'} • Base UOM: ${product.base_uom}` : ''"
      :breadcrumbs="[{ label: 'Inventory' }, { label: 'Products', to: '/inventory' }, { label: 'Variants' }]"
    >
      <template #actions>
        <BaseButton variant="outline" size="sm" icon="ri-arrow-left-line" @click="router.push('/inventory')">
          All Products
        </BaseButton>
        <BaseButton v-if="product && (can('catalog:product:create') || can('catalog:product:edit'))" variant="primary" size="sm" icon="ri-shape-line" @click="isVariantsOpen = true">
          Manage Variants
        </BaseButton>
      </template>
    </BasePageHeader>

    <p v-if="error" role="alert" class="p-4 rounded-md border border-status-danger text-xs text-neutral-700 dark:text-neutral-300">
      {{ error }}
    </p>

    <BaseCard :padded="false">
      <div class="p-4 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 items-end">
        <BaseSelect
          :model-value="productId"
          label="Product"
          :options="productOptions"
          @update:model-value="(id) => router.push(`/inventory/products/${id}`)"
        />
        <BaseInput v-model="search" label="Search" placeholder="Variant, SKU or barcode..." prefix-icon="ri-search-line" />
        <BaseSelect v-model="status" label="Status" :options="statusOptions" :searchable="false" />
        <BaseSelect v-model="stock" label="Stock" :options="stockOptions" :searchable="false" />
        <BaseSelect
          v-for="option in attributeOptions"
          :key="option.name"
          :model-value="attributes[option.name] ?? ''"
          :label="option.name"
          :options="option.choices"
          @update:model-value="(value) => (attributes[option.name] = String(value))"
        />
      </div>

      <div class="flex justify-end px-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
        <BaseButton variant="outline" size="sm" icon="ri-barcode-line" :disabled="!selected.length" @click="printLabels(selected)">
          Print Labels ({{ selected.length }})
        </BaseButton>
      </div>

      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="4" />
      </div>

      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">
                <BaseCheckbox :model-value="allSelected" aria-label="Select all shown variants" @update:model-value="selectAll" />
              </th>
              <th class="py-4 px-6 font-medium">Variant</th>
              <th class="py-4 px-6 font-medium">SKU</th>
              <th class="py-4 px-6 font-medium">Barcodes</th>
              <th class="py-4 px-6 font-medium text-right">Retail</th>
              <th class="py-4 px-6 font-medium text-right">Cost</th>
              <th class="py-4 px-6 font-medium text-right">Stock</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-for="v in filtered" :key="v.id" data-testid="variant-table-row">
              <td class="py-4 px-6">
                <BaseCheckbox :model-value="selectedIds.has(v.id)" :aria-label="`Select ${v.variant_name}`" @update:model-value="select(v.id, $event)" />
              </td>
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">{{ v.variant_name }}</td>
              <td class="py-4 px-6 font-mono">{{ v.sku }}</td>
              <td class="py-4 px-6 font-mono">{{ v.barcodes?.join(', ') || '-' }}</td>
              <td class="py-4 px-6 text-right font-mono">{{ money(v.retail_price) }}</td>
              <td class="py-4 px-6 text-right font-mono">{{ money(v.cost_price) }}</td>
              <td class="py-4 px-6 text-right font-mono">{{ Number(v.stock_on_hand) }} {{ product?.base_uom }}</td>
              <td class="py-4 px-6">
                <BaseBadge :variant="v.inactive ? 'neutral' : 'success'" size="sm" dot>{{ v.inactive ? 'Inactive' : 'Active' }}</BaseBadge>
              </td>
              <td class="py-4 px-6 text-right">
                <div class="flex items-center justify-end gap-2">
                  <BaseButton variant="ghost" size="sm" icon="ri-barcode-line" @click="printLabels([v])">Print Barcode</BaseButton>
                  <BaseButton variant="ghost" size="sm" icon="ri-history-line" @click="router.push(`/inventory/ledger?variant_id=${v.id}`)">Ledger</BaseButton>
                </div>
              </td>
            </tr>
            <tr v-if="filtered.length === 0">
              <td colspan="9" class="py-8 text-center text-neutral-400">
                <i class="ri-box-3-line text-3xl mb-2 block" />
                <span>No variants match these filters.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <VariantsDrawer v-model="isVariantsOpen" :product-id="productId" @changed="load" />
    <LabelPrintDrawer :items="labelItems" @close="labelItems = null" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from '#imports'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseCheckbox from '~/components/common/BaseCheckbox.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseSelect from '~/components/common/BaseSelect.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import LabelPrintDrawer from '~/components/inventory/LabelPrintDrawer.vue'
import VariantsDrawer from '~/components/inventory/VariantsDrawer.vue'
import { useApi } from '~/composables/useApi'
import { usePermissions } from '~/composables/usePermissions'
import { useAuthStore } from '~/stores/auth'
import { useBrandingStore } from '~/stores/branding'
import type { LabelItem } from '~/utils/labels'
import { filterVariants, variantAttributes, type FilterableVariant } from '~/utils/variants'

interface Variant extends FilterableVariant {
  id: string
  retail_price: string
  cost_price: string
}
interface Product {
  id: string
  name: string
  base_uom: string
  category_name?: string
  variants: Variant[]
}

definePageMeta({ layout: 'default' })

const route = useRoute()
const router = useRouter()
const api = useApi()
const authStore = useAuthStore()
const branding = useBrandingStore()
const money = branding.formatMoney
const { can } = usePermissions()

const productId = computed(() => String(route.params.id))
const product = ref<Product | null>(null)
const products = ref<Product[]>([])
const isLoading = ref(true)
const error = ref('')
const isVariantsOpen = ref(false)
const labelItems = ref<LabelItem[] | null>(null)
const selectedIds = ref(new Set<string>())

const search = ref('')
const status = ref('all')
const stock = ref('all')
const attributes = ref<Record<string, string>>({})

const statusOptions = [
  { value: 'all', label: 'All statuses' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
]
const stockOptions = [
  { value: 'all', label: 'Any stock' },
  { value: 'in', label: 'In stock' },
  { value: 'out', label: 'Out of stock' },
]

const productOptions = computed(() =>
  products.value
    .filter((p) => p.variants.length > 1 || p.id === productId.value)
    .map((p) => ({ value: p.id, label: p.name })),
)

const attributeOptions = computed(() =>
  Object.entries(variantAttributes(product.value?.variants ?? [])).map(([name, values]) => ({
    name,
    choices: [{ value: '', label: `All ${name}` }, ...values.map((value) => ({ value, label: value }))],
  })),
)

const filtered = computed(() =>
  filterVariants(product.value?.variants ?? [], {
    search: search.value,
    status: status.value,
    stock: stock.value,
    attributes: attributes.value,
  }),
)

// Selection survives filtering, so a print can gather variants from several searches.
const selected = computed(() => (product.value?.variants ?? []).filter((v) => selectedIds.value.has(v.id)))
const allSelected = computed(() => filtered.value.length > 0 && filtered.value.every((v) => selectedIds.value.has(v.id)))

function select(id: string, on: boolean | unknown[]) {
  if (on) selectedIds.value.add(id)
  else selectedIds.value.delete(id)
}

function selectAll(on: boolean | unknown[]) {
  for (const v of filtered.value) select(v.id, on)
}

async function load() {
  error.value = ''
  const branch = authStore.activeBranch?.id
  const res = await api.get<Product>(`/catalog/products/${productId.value}${branch ? `?branch_id=${branch}` : ''}`)
  isLoading.value = false
  if (!res.success || !res.data) {
    product.value = null
    error.value = res.error?.message || 'Could not load the product'
    return
  }
  product.value = res.data
}

async function loadProducts() {
  const res = await api.get<Product[]>('/catalog/products')
  if (res.success && res.data) products.value = res.data
  else error.value = res.error?.message || 'Could not load the product list'
}

function printLabels(variants: Variant[]) {
  const p = product.value
  if (!p) return
  labelItems.value = variants.map((v) => ({
    id: v.id,
    name: p.name,
    variant: v.variant_name,
    sku: v.sku,
    barcode: v.barcodes?.[0],
    price: v.retail_price,
    uom: p.base_uom,
    stock: v.stock_on_hand,
  }))
}

watch(productId, () => {
  isLoading.value = true
  search.value = ''
  attributes.value = {}
  selectedIds.value.clear()
  load()
})
watch(() => authStore.activeBranch?.id, load)

onMounted(() => {
  branding.load()
  load()
  loadProducts()
})
</script>
