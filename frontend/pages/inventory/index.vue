<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Product Catalog Master"
      subtitle="Manage inventory items, SKUs, barcodes, and packaging unit conversions"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Products Master' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          @click="exportCatalog"
        >
          Export Catalog
        </BaseButton>
        <BaseButton
          variant="filled"
          size="sm"
          icon="ri-add-line"
          @click="isCreateDrawerOpen = true"
        >
          New Product
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Filters & Search Toolbar -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col sm:flex-row items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full sm:w-80">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search by product, SKU, or barcode..."
            prefix-icon="ri-search-line"
            @input="handleSearch"
          />
        </div>

        <div class="flex items-center gap-2 w-full sm:w-auto justify-end">
          <select
            v-model="selectedCategory"
            class="rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-xs text-neutral-700 dark:text-neutral-300 outline-none focus:border-primary"
            @change="fetchProducts"
          >
            <option value="">All Categories</option>
            <option value="Apparel">Apparel</option>
            <option value="Beverages & Pantry">Beverages & Pantry</option>
            <option value="General">General Merchandise</option>
          </select>

          <BaseButton
            variant="outline"
            size="sm"
            icon="ri-refresh-line"
            :loading="isLoading"
            @click="fetchProducts"
          >
            Refresh
          </BaseButton>
        </div>
      </div>

      <!-- Loading Skeleton Effect -->
      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="5" />
      </div>

      <!-- Products Data Grid Table -->
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Product Name & SKU</th>
              <th class="py-4 px-6 font-medium">Category / Brand</th>
              <th class="py-4 px-6 font-medium">Base UOM & Packs</th>
              <th class="py-4 px-6 font-medium text-right">Retail Price</th>
              <th class="py-4 px-6 font-medium text-right">Stock on Hand</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr
              v-for="product in products"
              :key="product.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <!-- Name & SKU -->
              <td class="py-4 px-6">
                <div>
                  <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
                    {{ product.name }}
                  </span>
                  <span class="text-neutral-400 font-mono text-xs mt-0 block">
                    {{ product.variants?.[0]?.sku || 'SKU-PENDING' }}
                  </span>
                </div>
              </td>

              <!-- Category & Brand -->
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                <span>{{ product.category_name || 'General' }}</span>
                <span v-if="product.brand_name" class="text-neutral-400 block text-xs">
                  {{ product.brand_name }}
                </span>
              </td>

              <!-- Base UOM & Packaging Packs -->
              <td class="py-4 px-6">
                <div class="flex items-center gap-2 flex-wrap">
                  <BaseBadge variant="neutral" size="sm">
                    Base: {{ product.base_uom }}
                  </BaseBadge>
                  <template v-for="pack in product.uom_conversions" :key="pack.uom_code">
                    <BaseBadge variant="primary" size="sm" :title="`Factor: 1 ${pack.uom_code} = ${pack.conversion_factor} ${product.base_uom}`">
                      {{ pack.uom_name || pack.uom_code }}
                    </BaseBadge>
                  </template>
                </div>
              </td>

              <!-- Pricing -->
              <td class="py-4 px-6 text-right font-medium text-neutral-900 dark:text-neutral-100">
                ${{ formatMoney(product.variants?.[0]?.retail_price || 0) }}
                <span class="text-neutral-400 block text-xs font-normal">
                  Cost: ${{ formatMoney(product.variants?.[0]?.cost_price || 0) }}
                </span>
              </td>

              <!-- Stock Balance -->
              <td class="py-4 px-6 text-right font-medium">
                <span :class="Number(product.total_stock) <= 15 ? 'text-amber-600 dark:text-amber-400' : 'text-neutral-900 dark:text-neutral-100'">
                  {{ product.total_stock }} {{ product.base_uom }}
                </span>
              </td>

              <!-- Status -->
              <td class="py-4 px-6">
                <BaseBadge
                  :variant="product.is_active ? 'success' : 'neutral'"
                  size="sm"
                  dot
                >
                  {{ product.is_active ? 'Active' : 'Archived' }}
                </BaseBadge>
              </td>

              <!-- Actions (Show, Edit, Print, Delete, 3-dots extra) -->
              <td class="py-4 px-6 text-right">
                <BaseTableActions
                  :show-view="true"
                  :show-edit="true"
                  :show-print="true"
                  :show-delete="true"
                  confirm-title="Archive Product"
                  confirm-message="Are you sure you want to archive this product? Active sales orders will retain historical snapshots."
                  :extra-actions="[
                    {
                      label: 'Manage UOM Conversions',
                      icon: 'ri-scales-line',
                      action: () => manageUOM(product),
                    },
                    {
                      label: 'Print Barcode Labels',
                      icon: 'ri-barcode-line',
                      action: () => printBarcodes(product),
                    },
                    {
                      label: 'View Stock Movement Ledger',
                      icon: 'ri-history-line',
                      action: () => viewLedger(product),
                    },
                  ]"
                  @view="viewProduct(product)"
                  @edit="editProduct(product)"
                  @print="printBarcodes(product)"
                  @delete="deleteProduct(product)"
                />
              </td>
            </tr>

            <!-- Empty State -->
            <tr v-if="products.length === 0">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-box-3-line text-3xl mb-2 block" />
                <span>No products found matching your search.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create Product Slide-Over / Drawer (No CRUD modals per guidelines) -->
    <div
      v-show="isCreateDrawerOpen"
      class="fixed inset-0 z-50 overflow-hidden"
    >
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isCreateDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-10">
        <div class="w-screen max-w-lg bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <!-- Drawer Header -->
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                New Catalog Product
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
                Create product master with SKU and packaging units
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
              @click="isCreateDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <!-- Drawer Form Body -->
          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <BaseInput
              v-model="createForm.name"
              label="Product Name"
              placeholder="e.g. Classic Cotton Crewneck T-Shirt"
              required
            />

            <BaseInput
              v-model="createForm.sku"
              label="SKU Identifier"
              placeholder="e.g. TSHIRT-01"
              required
            />

            <div class="grid grid-cols-2 gap-4">
              <div>
                <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
                  Base Stocking UOM
                </label>
                <select
                  v-model="createForm.base_uom"
                  class="w-full rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary"
                >
                  <option value="pcs">Piece (pcs)</option>
                  <option value="kg">Kilogram (kg)</option>
                  <option value="g">Gram (g)</option>
                  <option value="L">Liter (L)</option>
                </select>
              </div>

              <BaseInput
                v-model="createForm.barcode"
                label="Primary Barcode"
                placeholder="e.g. 890103001245"
                prefix-icon="ri-barcode-line"
              />
            </div>

            <div class="grid grid-cols-2 gap-4">
              <BaseInput
                v-model="createForm.retail_price"
                type="number"
                label="Selling Retail Price ($)"
                placeholder="0.00"
                required
              />
              <BaseInput
                v-model="createForm.cost_price"
                type="number"
                label="Vendor Cost Price ($)"
                placeholder="0.00"
                required
              />
            </div>

            <BaseInput
              v-model="createForm.initial_stock"
              type="number"
              label="Initial Opening Stock"
              placeholder="0"
              hint="Initial stock deposited into default warehouse"
            />
          </div>

          <!-- Drawer Actions -->
          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              variant="outline"
              size="sm"
              @click="isCreateDrawerOpen = false"
            >
              Cancel
            </BaseButton>
            <BaseButton
              variant="filled"
              size="sm"
              :loading="isSubmitting"
              icon="ri-save-line"
              @click="handleCreateProduct"
            >
              Save Product
            </BaseButton>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from '#imports'
import { useApi } from '~/composables/useApi'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseTableActions from '~/components/common/BaseTableActions.vue'

const router = useRouter()
const api = useApi()

const isLoading = ref(true)
const isSubmitting = ref(false)
const isCreateDrawerOpen = ref(false)
const searchQuery = ref('')
const selectedCategory = ref('')

const products = ref<any[]>([])

const createForm = reactive({
  name: '',
  sku: '',
  base_uom: 'pcs',
  barcode: '',
  retail_price: '24.50',
  cost_price: '12.00',
  initial_stock: '50',
})

async function fetchProducts() {
  isLoading.value = true
  try {
    const queryParams = new URLSearchParams()
    if (searchQuery.value) queryParams.set('q', searchQuery.value)
    const res = await api.get<any>(`/catalog/products?${queryParams.toString()}`)
    products.value = res?.data || []
  } catch (err) {
    console.error('Error fetching catalog products:', err)
  } finally {
    isLoading.value = false
  }
}

let searchTimer: any = null
function handleSearch() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    fetchProducts()
  }, 300)
}

function formatMoney(val: any): string {
  const num = Number(val) || 0
  return num.toFixed(2)
}

async function handleCreateProduct() {
  if (!createForm.name) return
  isSubmitting.value = true
  try {
    const payload = {
      name: createForm.name,
      sku: createForm.sku,
      base_uom: createForm.base_uom,
      retail_price: createForm.retail_price,
      cost_price: createForm.cost_price,
      initial_stock: createForm.initial_stock,
      barcodes: createForm.barcode ? [createForm.barcode] : [],
    }
    await api.post('/catalog/products', payload)
    isCreateDrawerOpen.value = false
    await fetchProducts()
  } catch (err: any) {
    alert(err?.data?.message || 'Failed to create product')
  } finally {
    isSubmitting.value = false
  }
}

function viewProduct(p: any) {
  alert(`Product Detail: ${p.name} (SKU: ${p.variants?.[0]?.sku || 'N/A'})`)
}

function editProduct(p: any) {
  alert(`Edit Product: ${p.name}`)
}

function printBarcodes(p: any) {
  alert(`Printing barcode label for ${p.name}...`)
}

function deleteProduct(p: any) {
  alert(`Archiving product ${p.name}...`)
}

function manageUOM(p: any) {
  alert(`Managing UOM packaging conversions for: ${p.name}`)
}

function viewLedger(p: any) {
  router.push('/inventory/stock')
}

function exportCatalog() {
  alert('Exporting full catalog to CSV/Excel...')
}

onMounted(() => {
  fetchProducts()
})
</script>

