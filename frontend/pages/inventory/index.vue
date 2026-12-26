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
          :disabled="products.length === 0"
          @click="exportCatalog"
        >
          Export Catalog
        </BaseButton>
        <BaseButton
          v-if="can('catalog:product:create')"
          variant="outline"
          size="sm"
          icon="ri-file-upload-line"
          @click="isImportModalOpen = true"
        >
          Import CSV
        </BaseButton>
        <BaseButton
          v-if="can('catalog:product:create')"
          variant="primary"
          size="sm"
          icon="ri-add-line"
          @click="openCreateDrawer"
        >
          New Product
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Feedback Banner -->
    <div
      v-if="feedbackBanner"
      :class="[
        'p-4 rounded-lg border flex items-center justify-between gap-4 text-xs',
        feedbackBanner.type === 'success'
          ? 'bg-emerald-50 dark:bg-emerald-950/30 border-emerald-200 dark:border-emerald-900/50 text-emerald-700 dark:text-emerald-300'
          : 'bg-rose-50 dark:bg-rose-950/30 border-rose-200 dark:border-rose-900/50 text-rose-700 dark:text-rose-300',
      ]"
    >
      <div class="flex items-center gap-2">
        <i
          :class="[
            feedbackBanner.type === 'success' ? 'ri-checkbox-circle-line' : 'ri-error-warning-line',
            'text-base shrink-0',
          ]"
        />
        <span>{{ feedbackBanner.message }}</span>
      </div>
      <button
        type="button"
        class="p-2 rounded-md hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 transition-colors cursor-pointer"
        @click="feedbackBanner = null"
      >
        <i class="ri-close-line text-sm" />
      </button>
    </div>

    <!-- Filters & Search Toolbar -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full lg:w-80">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search by product, SKU, or barcode..."
            prefix-icon="ri-search-line"
            @input="handleSearch"
          />
        </div>

        <div class="flex flex-wrap items-center gap-4 w-full lg:w-auto justify-end">
          <BaseToggle
            v-if="authStore.activeBranch?.id"
            v-model="scopeToActiveBranch"
            :label="`Branch Stock (${authStore.branchName})`"
          />

          <div class="w-48">
            <BaseSelect
              v-model="selectedCategoryId"
              :options="categoryFilterOptions"
              placeholder="All Categories"
              @update:model-value="fetchProducts"
            />
          </div>

          <div class="w-40">
            <BaseSelect
              v-model="selectedStatus"
              :options="statusFilterOptions"
              :searchable="false"
              placeholder="Active Products"
              @update:model-value="fetchProducts"
            />
          </div>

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
              <th class="py-4 px-6 font-medium">Product Name &amp; SKU</th>
              <th class="py-4 px-6 font-medium">Category / Brand</th>
              <th class="py-4 px-6 font-medium">Base UOM &amp; Packs</th>
              <th class="py-4 px-6 font-medium text-right">Retail Price</th>
              <th class="py-4 px-6 font-medium text-right">
                {{ scopeToActiveBranch && authStore.activeBranch?.id ? 'Branch Stock' : 'Org Stock' }}
              </th>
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
                  <div class="flex items-center gap-2">
                    <button
                      type="button"
                      class="font-semibold text-neutral-900 dark:text-neutral-100 hover:text-primary text-left block cursor-pointer"
                      @click="viewProduct(product)"
                    >
                      {{ product.name }}
                    </button>
                    <BaseBadge v-if="product.product_type === 'service'" variant="primary" size="sm">
                      Service
                    </BaseBadge>
                    <BaseBadge v-if="activeVariantCount(product) > 1" variant="neutral" size="sm">
                      {{ activeVariantCount(product) }} variants
                    </BaseBadge>
                  </div>
                  <span class="text-neutral-400 font-mono text-xs mt-0 block">
                    {{ product.variants?.[0]?.sku || 'SKU-PENDING' }}
                    <template v-if="product.variants?.[0]?.barcodes?.[0]">
                      &bull; {{ product.variants[0].barcodes[0] }}
                    </template>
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
                    <BaseBadge
                      variant="primary"
                      size="sm"
                      :title="`1 ${pack.uom_code} = ${pack.conversion_factor} ${product.base_uom}`"
                    >
                      {{ pack.uom_name || pack.uom_code }} (×{{ pack.conversion_factor }})
                    </BaseBadge>
                  </template>
                </div>
              </td>

              <!-- Pricing -->
              <td class="py-4 px-6 text-right font-medium text-neutral-900 dark:text-neutral-100">
                {{ money(product.variants?.[0]?.retail_price || 0) }}
                <span class="text-neutral-400 block text-xs font-normal">
                  Cost: {{ money(product.variants?.[0]?.cost_price || 0) }}
                </span>
              </td>

              <!-- Stock Balance -->
              <td class="py-4 px-6 text-right font-medium">
                <template v-if="product.product_type === 'service'">
                  <span class="text-neutral-400 italic text-xs">
                    Non-Inventory
                  </span>
                </template>
                <template v-else>
                  <span :class="Number(displayedStock(product)) <= 15 ? 'text-amber-600 dark:text-amber-400' : 'text-neutral-900 dark:text-neutral-100'">
                    {{ displayedStock(product) }} {{ product.base_uom }}
                  </span>
                  <span
                    v-if="scopeToActiveBranch && authStore.activeBranch?.id && product.org_total_stock !== undefined"
                    class="text-neutral-400 block text-xs font-normal"
                  >
                    Org total: {{ product.org_total_stock }} {{ product.base_uom }}
                  </span>
                </template>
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

              <!-- Actions -->
              <td class="py-4 px-6 text-right">
                <BaseTableActions
                  :show-view="true"
                  :show-edit="can('catalog:product:edit')"
                  :show-print="true"
                  :show-delete="can('catalog:product:delete') && product.is_active"
                  confirm-title="Archive Product"
                  :confirm-message="`Are you sure you want to archive ${product.name}? Historical sales and ledger entries will stay intact.`"
                  :extra-actions="buildExtraActions(product)"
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
                <span>No products found matching your search or filter criteria.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create Product Slide-Over Drawer -->
    <div v-if="isCreateDrawerOpen" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isCreateDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-lg bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <!-- Drawer Header -->
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                New Catalog Product
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Create product master with SKU, pricing, and opening warehouse stock
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isCreateDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <!-- Drawer Form Body -->
          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <div
              v-if="drawerError"
              class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300"
            >
              {{ drawerError }}
            </div>

            <!-- Product Classification: Standard Physical Item vs Service -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1.5">
                Product Type
              </label>
              <div class="grid grid-cols-2 gap-2 p-1 bg-neutral-100 dark:bg-neutral-800 rounded-lg">
                <button
                  type="button"
                  :class="[
                    'flex items-center justify-center gap-2 py-2 px-3 rounded-md text-xs font-medium transition-all cursor-pointer',
                    createForm.product_type === 'standard'
                      ? 'bg-white dark:bg-neutral-700 text-neutral-900 dark:text-white shadow-xs'
                      : 'text-neutral-500 hover:text-neutral-900 dark:hover:text-white',
                  ]"
                  @click="createForm.product_type = 'standard'"
                >
                  <i class="ri-box-3-line text-sm" />
                  <span>Physical Product</span>
                </button>
                <button
                  type="button"
                  :class="[
                    'flex items-center justify-center gap-2 py-2 px-3 rounded-md text-xs font-medium transition-all cursor-pointer',
                    createForm.product_type === 'service'
                      ? 'bg-white dark:bg-neutral-700 text-neutral-900 dark:text-white shadow-xs'
                      : 'text-neutral-500 hover:text-neutral-900 dark:hover:text-white',
                  ]"
                  @click="createForm.product_type = 'service'"
                >
                  <i class="ri-customer-service-2-line text-sm" />
                  <span>Service / Non-Inventory</span>
                </button>
              </div>
            </div>

            <BaseInput
              v-model="createForm.name"
              label="Product Name"
              placeholder="e.g. Classic Cotton Crewneck T-Shirt"
              required
            />

            <div class="grid grid-cols-2 gap-4">
              <BaseInput
                v-model="createForm.sku"
                label="SKU Identifier"
                placeholder="e.g. TSHIRT-01"
                required
              />
              <BaseInput
                v-model="createForm.variant_name"
                label="Variant Label"
                placeholder="e.g. Standard / Medium"
              />
            </div>

            <div class="grid grid-cols-2 gap-4">
              <BaseSelect
                v-model="createForm.category_id"
                label="Category"
                :options="categorySelectOptions"
                placeholder="Select category..."
              />
              <BaseSelect
                v-model="createForm.brand_id"
                label="Brand"
                :options="brandSelectOptions"
                placeholder="Select brand..."
              />
            </div>

            <div class="grid grid-cols-2 gap-4">
              <BaseSelect
                v-model="createForm.base_uom"
                label="Base Stocking UOM"
                :options="uomSelectOptions"
                placeholder="Select base UOM..."
                required
              />
              <BaseInput
                v-model="createForm.barcode"
                label="Primary Barcode"
                placeholder="e.g. 890103001245"
                prefix-icon="ri-barcode-line"
              />
            </div>

            <div class="grid grid-cols-3 gap-4">
              <BaseInput
                v-model="createForm.retail_price"
                type="number"
                :label="withCurrency('Retail Price')"
                placeholder="0.00"
                required
              />
              <BaseInput
                v-model="createForm.wholesale_price"
                type="number"
                :label="withCurrency('Wholesale')"
                placeholder="0.00"
              />
              <BaseInput
                v-model="createForm.cost_price"
                type="number"
                :label="withCurrency('Cost Price')"
                placeholder="0.00"
                required
              />
            </div>

            <div v-if="createForm.product_type !== 'service'" class="grid grid-cols-2 gap-4">
              <BaseInput
                v-model="createForm.initial_stock"
                type="number"
                label="Opening Stock"
                placeholder="0"
              />
              <BaseSelect
                v-model="createForm.warehouse_id"
                label="Opening Warehouse"
                :options="warehouseSelectOptions"
                placeholder="Select warehouse..."
              />
            </div>
            <div
              v-else
              class="p-3 bg-neutral-50 dark:bg-neutral-800/40 rounded-lg border border-neutral-200 dark:border-neutral-800 text-[11px] text-neutral-500 flex items-center gap-2"
            >
              <i class="ri-information-line text-sm text-primary" />
              <span>Services do not hold physical stock levels or require warehouse storage tracking.</span>
            </div>

            <BaseCheckbox
              v-model="createForm.has_variants"
              label="This product has variants"
              hint="Add sizes, colours and so on after saving"
            />

            <BaseInput
              v-model="createForm.description"
              label="Description"
              placeholder="Optional product specification or shelf note"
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
              variant="primary"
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

    <!-- Edit Product Slide-Over Drawer -->
    <div v-if="isEditDrawerOpen" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isEditDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-lg bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                Edit Product Master
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Update pricing, barcodes, classification, and catalog status
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isEditDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <div
              v-if="drawerError"
              class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300"
            >
              {{ drawerError }}
            </div>

            <!-- Product Classification: Standard Physical Item vs Service -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1.5">
                Product Type
              </label>
              <div class="grid grid-cols-2 gap-2 p-1 bg-neutral-100 dark:bg-neutral-800 rounded-lg">
                <button
                  type="button"
                  :class="[
                    'flex items-center justify-center gap-2 py-2 px-3 rounded-md text-xs font-medium transition-all cursor-pointer',
                    editForm.product_type === 'standard'
                      ? 'bg-white dark:bg-neutral-700 text-neutral-900 dark:text-white shadow-xs'
                      : 'text-neutral-500 hover:text-neutral-900 dark:hover:text-white',
                  ]"
                  @click="editForm.product_type = 'standard'"
                >
                  <i class="ri-box-3-line text-sm" />
                  <span>Physical Product</span>
                </button>
                <button
                  type="button"
                  :class="[
                    'flex items-center justify-center gap-2 py-2 px-3 rounded-md text-xs font-medium transition-all cursor-pointer',
                    editForm.product_type === 'service'
                      ? 'bg-white dark:bg-neutral-700 text-neutral-900 dark:text-white shadow-xs'
                      : 'text-neutral-500 hover:text-neutral-900 dark:hover:text-white',
                  ]"
                  @click="editForm.product_type = 'service'"
                >
                  <i class="ri-customer-service-2-line text-sm" />
                  <span>Service / Non-Inventory</span>
                </button>
              </div>
            </div>

            <BaseInput
              v-model="editForm.name"
              label="Product Name"
              required
            />

            <div
              v-if="editForm.multi_variant"
              class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-800/40 flex items-center justify-between gap-4 text-xs text-neutral-600 dark:text-neutral-400"
            >
              <span>SKUs, prices and barcodes are set per variant.</span>
              <BaseButton variant="outline" size="sm" icon="ri-shape-line" @click="manageVariants(editForm.id)">
                Manage Variants
              </BaseButton>
            </div>

            <div v-if="!editForm.multi_variant" class="grid grid-cols-2 gap-4">
              <BaseInput
                v-model="editForm.sku"
                label="SKU Identifier"
                required
              />
              <BaseInput
                v-model="editForm.variant_name"
                label="Variant Label"
              />
            </div>

            <div class="grid grid-cols-2 gap-4">
              <BaseSelect
                v-model="editForm.category_id"
                label="Category"
                :options="categorySelectOptions"
              />
              <BaseSelect
                v-model="editForm.brand_id"
                label="Brand"
                :options="brandSelectOptions"
              />
            </div>

            <div class="grid grid-cols-2 gap-4">
              <BaseSelect
                v-model="editForm.base_uom"
                label="Base Stocking UOM"
                :options="uomSelectOptions"
              />
              <BaseInput
                v-if="!editForm.multi_variant"
                v-model="editForm.barcodesText"
                label="Barcodes (comma separated)"
                prefix-icon="ri-barcode-line"
                placeholder="e.g. 890103001245"
              />
            </div>

            <div v-if="!editForm.multi_variant" class="grid grid-cols-3 gap-4">
              <BaseInput
                v-model="editForm.retail_price"
                type="number"
                :label="withCurrency('Retail Price')"
                required
              />
              <BaseInput
                v-model="editForm.wholesale_price"
                type="number"
                :label="withCurrency('Wholesale')"
              />
              <BaseInput
                v-model="editForm.cost_price"
                type="number"
                :label="withCurrency('Cost Price')"
                required
              />
            </div>

            <BaseInput
              v-model="editForm.description"
              label="Description"
              placeholder="Optional description"
            />

            <div class="pt-2">
              <BaseToggle
                v-model="editForm.is_active"
                label="Product Active"
                hint="Archived products remain visible in historical reports and invoices"
              />
            </div>
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              variant="outline"
              size="sm"
              @click="isEditDrawerOpen = false"
            >
              Cancel
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="isSubmitting"
              icon="ri-save-line"
              @click="handleUpdateProduct"
            >
              Save Changes
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Product Detail Slide-Over Drawer -->
    <div v-if="isDetailDrawerOpen" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isDetailDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-xl bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100 truncate">
                  {{ detailProduct?.name || 'Product Details' }}
                </h3>
                <BaseBadge
                  v-if="detailProduct"
                  :variant="detailProduct.is_active ? 'success' : 'neutral'"
                  size="sm"
                  dot
                >
                  {{ detailProduct.is_active ? 'Active' : 'Archived' }}
                </BaseBadge>
              </div>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                {{ detailProduct?.category_name || 'General' }}
                <template v-if="detailProduct?.brand_name"> &bull; {{ detailProduct.brand_name }}</template>
                &bull; Base UOM: {{ detailProduct?.base_uom }}
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isDetailDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <div class="py-6 space-y-6 overflow-y-auto flex-1">
            <div v-if="isDetailLoading" class="py-4">
              <BaseSkeleton variant="table-row" :count="3" />
            </div>

            <template v-else-if="detailProduct">
              <p v-if="detailProduct.description" class="text-xs text-neutral-600 dark:text-neutral-400">
                {{ detailProduct.description }}
              </p>

              <!-- Pricing & Variants -->
              <div class="space-y-2">
                <div class="flex items-center justify-between">
                  <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                    SKU &amp; Pricing Matrix
                  </h4>
                  <BaseButton
                    v-if="can('catalog:product:create') || can('catalog:product:edit')"
                    variant="outline"
                    size="sm"
                    icon="ri-shape-line"
                    @click="manageVariants(detailProduct.id)"
                  >
                    Manage Variants
                  </BaseButton>
                </div>
                <div
                  v-for="v in detailProduct.variants"
                  :key="v.id"
                  class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-950/30 space-y-2"
                >
                  <div class="flex items-center justify-between gap-2">
                    <div>
                      <span class="font-mono text-xs font-semibold text-neutral-900 dark:text-neutral-100">{{ v.sku }}</span>
                      <span class="text-xs text-neutral-500 ml-2">{{ v.variant_name }}</span>
                      <BaseBadge v-if="v.inactive" variant="neutral" size="sm">Inactive</BaseBadge>
                    </div>
                    <BaseButton
                      variant="ghost"
                      size="sm"
                      icon="ri-history-line"
                      @click="viewLedger(detailProduct, v.id)"
                    >
                      View Ledger
                    </BaseButton>
                  </div>

                  <div class="grid grid-cols-3 gap-4 pt-2 border-t border-neutral-200 dark:border-neutral-800 text-xs">
                    <div>
                      <span class="text-neutral-400 block">Retail Price</span>
                      <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ money(v.retail_price) }}</span>
                    </div>
                    <div>
                      <span class="text-neutral-400 block">Wholesale Price</span>
                      <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ money(v.wholesale_price) }}</span>
                    </div>
                    <div>
                      <span class="text-neutral-400 block">Cost Price</span>
                      <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ money(v.cost_price) }}</span>
                    </div>
                  </div>

                  <div v-if="v.barcodes?.length" class="flex items-center gap-2 flex-wrap pt-2">
                    <span class="text-xs text-neutral-400">Barcodes:</span>
                    <BaseBadge v-for="bc in v.barcodes" :key="bc" variant="neutral" size="sm">
                      <span class="font-mono">{{ bc }}</span>
                    </BaseBadge>
                  </div>
                </div>
              </div>

              <!-- Multi-Warehouse Stock Breakdown -->
              <div class="space-y-2">
                <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                  Stock Distribution by Warehouse
                </h4>
                <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
                  <table class="w-full text-left text-xs">
                    <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500">
                      <tr>
                        <th class="py-2 px-4 font-medium">Warehouse &amp; Branch</th>
                        <th class="py-2 px-4 font-medium text-right">On Hand</th>
                        <th class="py-2 px-4 font-medium text-right">Available</th>
                      </tr>
                    </thead>
                    <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                      <tr
                        v-for="ws in detailProduct.warehouse_stock || []"
                        :key="`${ws.warehouse_id}:${ws.variant_id}`"
                      >
                        <td class="py-2 px-4">
                          <div class="flex items-center gap-2">
                            <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ ws.warehouse_name }}</span>
                            <BaseBadge
                              v-if="ws.branch_id && ws.branch_id === authStore.activeBranch?.id"
                              variant="primary"
                              size="sm"
                            >
                              Active Branch
                            </BaseBadge>
                          </div>
                          <span class="text-neutral-400 block">{{ ws.branch_name }} ({{ ws.warehouse_code }})</span>
                        </td>
                        <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                          {{ ws.quantity_on_hand }} {{ detailProduct.base_uom }}
                        </td>
                        <td class="py-2 px-4 text-right font-semibold text-emerald-600 dark:text-emerald-400">
                          {{ ws.available_stock }} {{ detailProduct.base_uom }}
                        </td>
                      </tr>
                      <tr v-if="!detailProduct.warehouse_stock?.length">
                        <td colspan="3" class="py-4 px-4 text-center text-neutral-400">
                          No stock records posted across warehouses yet.
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>

              <!-- UOM Packaging Conversions -->
              <div class="space-y-2">
                <div class="flex items-center justify-between">
                  <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                    Packaging UOM Conversions
                  </h4>
                  <BaseButton
                    v-if="can('catalog:product:edit')"
                    variant="outline"
                    size="sm"
                    icon="ri-scales-line"
                    @click="manageUOM(detailProduct)"
                  >
                    Manage Packs
                  </BaseButton>
                </div>
                <div v-if="detailProduct.uom_conversions?.length" class="space-y-2">
                  <div
                    v-for="conv in detailProduct.uom_conversions"
                    :key="conv.uom_code"
                    class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 flex items-center justify-between text-xs"
                  >
                    <div>
                      <span class="font-semibold text-neutral-900 dark:text-neutral-100">
                        1 {{ conv.uom_name || conv.uom_code }} = {{ conv.conversion_factor }} {{ detailProduct.base_uom }}
                      </span>
                      <span v-if="conv.barcode" class="text-neutral-400 font-mono block">
                        Barcode: {{ conv.barcode }}
                      </span>
                    </div>
                    <span v-if="conv.custom_price" class="font-semibold text-neutral-900 dark:text-neutral-100">
                      {{ money(conv.custom_price) }}
                    </span>
                  </div>
                </div>
                <p v-else class="text-xs text-neutral-400">
                  Sold strictly in base unit ({{ detailProduct.base_uom }}).
                </p>
              </div>
            </template>
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              v-if="detailProduct"
              variant="outline"
              size="sm"
              icon="ri-barcode-line"
              @click="printBarcodes(detailProduct)"
            >
              Print Barcode
            </BaseButton>
            <BaseButton
              v-if="detailProduct && can('catalog:product:edit')"
              variant="primary"
              size="sm"
              icon="ri-edit-line"
              @click="() => { isDetailDrawerOpen = false; editProduct(detailProduct) }"
            >
              Edit Product
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Manage UOM Conversions Slide-Over Drawer -->
    <div v-if="isUomDrawerOpen && uomTargetProduct" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isUomDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-md bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                Packaging UOM Conversions
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                {{ uomTargetProduct.name }} (Base: {{ uomTargetProduct.base_uom }})
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isUomDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <div class="py-6 space-y-6 overflow-y-auto flex-1">
            <div
              v-if="drawerError"
              class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300"
            >
              {{ drawerError }}
            </div>

            <!-- Configured Packs -->
            <div class="space-y-2">
              <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                Active Packaging Units
              </h4>
              <div
                v-for="conv in uomTargetProduct.uom_conversions || []"
                :key="conv.uom_id || conv.uom_code"
                class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 flex items-center justify-between gap-2 text-xs"
              >
                <div>
                  <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
                    {{ conv.uom_name || conv.uom_code }} ({{ conv.uom_code }})
                  </span>
                  <span class="text-neutral-500 block">
                    Factor: 1 {{ conv.uom_code }} = {{ conv.conversion_factor }} {{ uomTargetProduct.base_uom }}
                  </span>
                  <span v-if="conv.barcode || conv.custom_price" class="text-neutral-400 font-mono block">
                    <template v-if="conv.barcode">Barcode: {{ conv.barcode }}</template>
                    <template v-if="conv.custom_price"> &bull; Price: {{ money(conv.custom_price) }}</template>
                  </span>
                </div>
                <button
                  type="button"
                  class="p-2 rounded-md text-neutral-400 hover:text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/30 transition-colors cursor-pointer"
                  title="Remove UOM conversion"
                  :disabled="isSubmitting"
                  @click="removeUomConversion(conv.uom_id || conv.uom_code)"
                >
                  <i class="ri-delete-bin-line text-base" />
                </button>
              </div>
              <p v-if="!uomTargetProduct.uom_conversions?.length" class="text-xs text-neutral-400">
                No packaging conversions defined for this product yet.
              </p>
            </div>

            <!-- Add New Pack Form -->
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/40 border border-neutral-200 dark:border-neutral-800 space-y-4">
              <h4 class="text-xs font-semibold text-neutral-900 dark:text-neutral-100">
                Add or Update Packaging Unit
              </h4>

              <BaseSelect
                v-model="uomForm.uom_id"
                label="Target Packaging UOM"
                :options="packUomOptions"
                placeholder="Select packaging unit..."
                required
              />

              <BaseInput
                v-model="uomForm.conversion_factor"
                type="number"
                :label="`Base Units per Pack (${uomTargetProduct.base_uom})`"
                placeholder="e.g. 12"
                required
              />

              <BaseInput
                v-model="uomForm.custom_price"
                type="number"
                :label="withCurrency('Custom Pack Retail Price')"
                placeholder="Optional override price"
              />

              <BaseInput
                v-model="uomForm.barcode"
                label="Pack Barcode"
                placeholder="Optional carton/box barcode"
                prefix-icon="ri-barcode-line"
              />
            </div>
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton variant="outline" size="sm" @click="isUomDrawerOpen = false">
              Close
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="isSubmitting"
              icon="ri-add-line"
              @click="saveUomConversion"
            >
              Save Conversion
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <VariantsDrawer
      v-model="isVariantsOpen"
      :product-id="variantsProductId"
      @changed="fetchProducts"
    />

    <!-- Barcode Print Preview Modal -->
    <BaseModal
      v-model="isBarcodeModalOpen"
      title="Barcode Label Preview"
      subtitle="Ready for thermal or standard label printer output"
      size="sm"
    >
      <div v-if="barcodeTargetProduct" class="space-y-4">
        <div class="p-6 rounded-lg border-2 border-dashed border-neutral-300 dark:border-neutral-700 bg-white text-neutral-900 text-center space-y-2">
          <p class="text-sm font-semibold text-neutral-900">
            {{ barcodeTargetProduct.name }}
          </p>
          <p class="text-xs text-neutral-500 font-mono">
            SKU: {{ barcodeTargetProduct.variants?.[0]?.sku || 'N/A' }}
          </p>
          <div class="py-2 flex items-center justify-center gap-0">
            <span
              v-for="(barWidth, idx) in barcodeStrips"
              :key="idx"
              :style="{ width: `${barWidth}px` }"
              :class="idx % 2 === 0 ? 'bg-neutral-900 h-12' : 'bg-white h-12'"
            />
          </div>
          <p class="text-xs font-mono tracking-widest text-neutral-800">
            {{ primaryBarcodeText }}
          </p>
          <p class="text-base font-semibold text-primary">
            {{ money(barcodeTargetProduct.variants?.[0]?.retail_price || 0) }} / {{ barcodeTargetProduct.base_uom }}
          </p>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="outline" size="sm" @click="isBarcodeModalOpen = false">
          Close
        </BaseButton>
        <BaseButton variant="primary" size="sm" icon="ri-printer-line" @click="triggerBrowserPrint">
          Print Label
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Bulk CSV/Excel Import Modal -->
    <BulkImportModal
      v-model="isImportModalOpen"
      @success="handleImportSuccess"
    />
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useRouter } from '#imports'
import { useApi } from '~/composables/useApi'
import { useAuthStore } from '~/stores/auth'
import { usePermissions } from '~/composables/usePermissions'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseTableActions from '~/components/common/BaseTableActions.vue'
import BaseToggle from '~/components/common/BaseToggle.vue'
import BaseCheckbox from '~/components/common/BaseCheckbox.vue'
import BaseModal from '~/components/common/BaseModal.vue'
import BulkImportModal from '~/components/inventory/BulkImportModal.vue'
import VariantsDrawer from '~/components/inventory/VariantsDrawer.vue'
import type { DropdownItem } from '~/components/common/BaseDropdown.vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

definePageMeta({
  layout: 'default',
})

const router = useRouter()
const api = useApi()
const authStore = useAuthStore()
const { can } = usePermissions()

const isLoading = ref(true)
const isSubmitting = ref(false)
const isDetailLoading = ref(false)
const searchQuery = ref('')
const selectedCategoryId = ref<string | number>('')
const selectedStatus = ref<string | number>('active')
const scopeToActiveBranch = ref(true)

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const drawerError = ref('')

const isCreateDrawerOpen = ref(false)
const isEditDrawerOpen = ref(false)
const isDetailDrawerOpen = ref(false)
const isUomDrawerOpen = ref(false)
const isBarcodeModalOpen = ref(false)
const isImportModalOpen = ref(false)
const isVariantsOpen = ref(false)
const variantsProductId = ref('')

const products = ref<any[]>([])
const categories = ref<any[]>([])
const brands = ref<any[]>([])
const uoms = ref<any[]>([])
const warehouses = ref<any[]>([])

const detailProduct = ref<any | null>(null)
const uomTargetProduct = ref<any | null>(null)
const barcodeTargetProduct = ref<any | null>(null)

const createForm = reactive({
  name: '',
  sku: '',
  variant_name: 'Standard',
  product_type: 'standard',
  category_id: '' as string | number,
  brand_id: '' as string | number,
  base_uom: 'PCS',
  barcode: '',
  retail_price: '24.50',
  wholesale_price: '16.00',
  cost_price: '12.00',
  initial_stock: '0',
  warehouse_id: '' as string | number,
  description: '',
  has_variants: false,
})

const editForm = reactive({
  id: '',
  variant_id: '',
  name: '',
  sku: '',
  variant_name: '',
  product_type: 'standard',
  category_id: '' as string | number,
  brand_id: '' as string | number,
  base_uom: 'PCS',
  barcodesText: '',
  retail_price: '0.00',
  wholesale_price: '0.00',
  cost_price: '0.00',
  description: '',
  is_active: true,
  multi_variant: false,
})

const uomForm = reactive({
  uom_id: '' as string | number,
  conversion_factor: '12',
  custom_price: '',
  barcode: '',
})

const categoryFilterOptions = computed<SelectOption[]>(() => [
  { value: '', label: 'All Categories' },
  ...categories.value.map((c) => ({
    value: c.id,
    label: c.name,
    sublabel: c.code,
  })),
])

const statusFilterOptions: SelectOption[] = [
  { value: 'active', label: 'Active Products' },
  { value: 'archived', label: 'Archived Only' },
  { value: 'all', label: 'All Statuses' },
]

const categorySelectOptions = computed<SelectOption[]>(() => [
  { value: '', label: 'Uncategorized' },
  ...categories.value.map((c) => ({
    value: c.id,
    label: c.name,
    sublabel: c.code,
  })),
])

const brandSelectOptions = computed<SelectOption[]>(() => [
  { value: '', label: 'No Brand' },
  ...brands.value.map((b) => ({
    value: b.id,
    label: b.name,
    sublabel: b.code,
  })),
])

const uomSelectOptions = computed<SelectOption[]>(() => {
  if (uoms.value.length === 0) {
    return [
      { value: 'PCS', label: 'Piece (PCS)' },
      { value: 'KG', label: 'Kilogram (KG)' },
      { value: 'G', label: 'Gram (G)' },
      { value: 'L', label: 'Liter (L)' },
    ]
  }
  return uoms.value.map((u) => ({
    value: u.code,
    label: `${u.name} (${u.code})`,
    sublabel: u.category_name,
  }))
})

const packUomOptions = computed<SelectOption[]>(() => {
  const baseCode = String(uomTargetProduct.value?.base_uom || '').toUpperCase()
  return uoms.value
    .filter((u) => String(u.code).toUpperCase() !== baseCode)
    .map((u) => ({
      value: u.id,
      label: `${u.name} (${u.code})`,
      sublabel: u.category_name,
    }))
})

const warehouseSelectOptions = computed<SelectOption[]>(() => {
  const activeBranchId = authStore.activeBranch?.id
  const active = warehouses.value.filter((w) => w.is_active !== false)
  const sorted = [...active].sort((a, b) => {
    const aMatch = activeBranchId && a.branch_id === activeBranchId ? 0 : 1
    const bMatch = activeBranchId && b.branch_id === activeBranchId ? 0 : 1
    return aMatch - bMatch || String(a.name).localeCompare(String(b.name))
  })
  return sorted.map((w) => ({
    value: w.id,
    label: w.name,
    sublabel: `${w.code} • ${w.branch_name || 'Unassigned'}`,
  }))
})

const primaryBarcodeText = computed(() => {
  if (!barcodeTargetProduct.value) return ''
  return (
    barcodeTargetProduct.value.variants?.[0]?.barcodes?.[0] ||
    barcodeTargetProduct.value.variants?.[0]?.sku ||
    '000000000000'
  )
})

const barcodeStrips = computed(() => {
  const code = primaryBarcodeText.value
  const widths: number[] = []
  for (let i = 0; i < Math.max(code.length * 2, 24); i++) {
    const ch = code.charCodeAt(i % Math.max(code.length, 1))
    widths.push(((ch + i) % 3) + 1)
  }
  return widths
})

function showBanner(type: 'success' | 'error', message: string) {
  feedbackBanner.value = { type, message }
}

function handleImportSuccess(count: number) {
  showBanner('success', `Bulk import successful: ${count} product(s) added or updated in catalog.`)
  fetchProducts()
}

function displayedStock(product: any): string | number {
  if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
    return product.total_stock ?? 0
  }
  return product.org_total_stock ?? product.total_stock ?? 0
}

function formatMoney(val: any): string {
  const num = Number(val) || 0
  return num.toFixed(2)
}

function manageVariants(productId: string) {
  isDetailDrawerOpen.value = false
  isEditDrawerOpen.value = false
  variantsProductId.value = productId
  isVariantsOpen.value = true
}

function activeVariantCount(product: any): number {
  return (product?.variants ?? []).filter((v: any) => !v.inactive).length
}

function buildExtraActions(product: any): DropdownItem[] {
  const actions: DropdownItem[] = []
  if (can('catalog:product:create') || can('catalog:product:edit')) {
    actions.push({
      label: 'Manage Variants',
      icon: 'ri-shape-line',
      action: () => manageVariants(product.id),
    })
  }
  if (can('catalog:product:edit')) {
    actions.push({
      label: 'Manage UOM Conversions',
      icon: 'ri-scales-line',
      action: () => manageUOM(product),
    })
  }
  actions.push(
    {
      label: 'Print Barcode Labels',
      icon: 'ri-barcode-line',
      action: () => printBarcodes(product),
    },
    {
      label: 'View Stock Movement Ledger',
      icon: 'ri-history-line',
      action: () => viewLedger(product),
    }
  )
  return actions
}

async function fetchLookups() {
  const [catRes, brandRes, uomRes, whRes] = await Promise.all([
    api.get<any[]>('/catalog/categories'),
    api.get<any[]>('/catalog/brands'),
    api.get<any[]>('/catalog/uoms'),
    api.get<any[]>('/settings/warehouses'),
  ])

  if (catRes?.success && Array.isArray(catRes.data)) {
    categories.value = catRes.data
  }
  if (brandRes?.success && Array.isArray(brandRes.data)) {
    brands.value = brandRes.data
  }
  if (uomRes?.success && Array.isArray(uomRes.data)) {
    uoms.value = uomRes.data
  }
  if (whRes?.success && Array.isArray(whRes.data)) {
    warehouses.value = whRes.data
  }
}

async function fetchProducts() {
  isLoading.value = true
  try {
    const queryParams = new URLSearchParams()
    if (searchQuery.value.trim()) queryParams.set('q', searchQuery.value.trim())
    if (selectedCategoryId.value) queryParams.set('category_id', String(selectedCategoryId.value))
    if (selectedStatus.value) queryParams.set('status', String(selectedStatus.value))
    if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
      queryParams.set('branch_id', authStore.activeBranch.id)
    }

    const res = await api.get<any[]>(`/catalog/products?${queryParams.toString()}`)
    if (res?.success) {
      products.value = res.data || []
    } else if (res?.error) {
      showBanner('error', res.error.message || 'Failed to load catalog products')
    }
  } catch (err) {
    console.error('Error fetching catalog products:', err)
    showBanner('error', 'Network error while fetching catalog products')
  } finally {
    isLoading.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | null = null
function handleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    fetchProducts()
  }, 300)
}

function defaultBranchWarehouseId(): string {
  const active = warehouses.value.filter((w) => w.is_active !== false)
  const branchMatch = authStore.activeBranch?.id
    ? active.find((w) => w.branch_id === authStore.activeBranch?.id)
    : undefined
  return branchMatch?.id || active[0]?.id || ''
}

function openCreateDrawer() {
  drawerError.value = ''
  createForm.name = ''
  createForm.sku = ''
  createForm.variant_name = 'Standard'
  createForm.product_type = 'standard'
  createForm.category_id = categories.value[0]?.id || ''
  createForm.brand_id = ''
  createForm.base_uom = uoms.value.find((u) => String(u.code).toUpperCase() === 'PCS')?.code || uoms.value[0]?.code || 'PCS'
  createForm.barcode = ''
  createForm.retail_price = '24.50'
  createForm.wholesale_price = '16.00'
  createForm.cost_price = '12.00'
  createForm.initial_stock = '0'
  createForm.warehouse_id = defaultBranchWarehouseId()
  createForm.description = ''
  createForm.has_variants = false
  isCreateDrawerOpen.value = true
}

async function handleCreateProduct() {
  if (!createForm.name.trim()) {
    drawerError.value = 'Product name is required.'
    return
  }
  isSubmitting.value = true
  drawerError.value = ''
  try {
    const payload: Record<string, any> = {
      name: createForm.name.trim(),
      description: createForm.description.trim(),
      product_type: createForm.product_type || 'standard',
      sku: createForm.sku.trim(),
      variant_name: createForm.variant_name.trim() || 'Standard',
      base_uom: String(createForm.base_uom || 'PCS'),
      retail_price: String(createForm.retail_price || '0'),
      wholesale_price: String(createForm.wholesale_price || '0'),
      cost_price: String(createForm.cost_price || '0'),
      initial_stock: createForm.product_type === 'service' ? '0' : String(createForm.initial_stock || '0'),
      barcodes: createForm.barcode.trim() ? [createForm.barcode.trim()] : [],
    }
    if (createForm.category_id) payload.category_id = String(createForm.category_id)
    if (createForm.brand_id) payload.brand_id = String(createForm.brand_id)
    if (createForm.product_type !== 'service' && createForm.warehouse_id) payload.warehouse_id = String(createForm.warehouse_id)

    const res = await api.post<any>('/catalog/products', payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to create product'
      return
    }
    isCreateDrawerOpen.value = false
    showBanner('success', `Product "${payload.name}" added to catalog.`)
    if (createForm.has_variants && res.data?.id) manageVariants(res.data.id)
    await fetchProducts()
  } catch (err: any) {
    drawerError.value = err?.message || 'Failed to create product'
  } finally {
    isSubmitting.value = false
  }
}

async function viewProduct(product: any) {
  detailProduct.value = product
  isDetailDrawerOpen.value = true
  isDetailLoading.value = true
  try {
    const params = new URLSearchParams()
    if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
      params.set('branch_id', authStore.activeBranch.id)
    }
    const qs = params.toString() ? `?${params.toString()}` : ''
    const res = await api.get<any>(`/catalog/products/${product.id}${qs}`)
    if (res?.success && res.data) {
      detailProduct.value = res.data
    }
  } finally {
    isDetailLoading.value = false
  }
}

function editProduct(product: any) {
  drawerError.value = ''
  const v = product.variants?.[0] || {}
  editForm.id = product.id
  editForm.variant_id = v.id || ''
  editForm.name = product.name || ''
  editForm.sku = v.sku || ''
  editForm.variant_name = v.variant_name || 'Standard'
  editForm.product_type = product.product_type || 'standard'
  editForm.category_id = product.category_id || ''
  editForm.brand_id = product.brand_id || ''
  editForm.base_uom = product.base_uom || 'PCS'
  editForm.barcodesText = Array.isArray(v.barcodes) ? v.barcodes.join(', ') : ''
  editForm.retail_price = String(v.retail_price ?? '0.00')
  editForm.wholesale_price = String(v.wholesale_price ?? '0.00')
  editForm.cost_price = String(v.cost_price ?? '0.00')
  editForm.description = product.description || ''
  editForm.is_active = product.is_active !== false
  editForm.multi_variant = (product.variants?.length ?? 0) > 1
  isEditDrawerOpen.value = true
}

async function handleUpdateProduct() {
  if (!editForm.name.trim()) {
    drawerError.value = 'Product name cannot be empty.'
    return
  }
  isSubmitting.value = true
  drawerError.value = ''
  try {
    const barcodes = editForm.barcodesText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)

    const payload: Record<string, any> = {
      name: editForm.name.trim(),
      description: editForm.description,
      product_type: editForm.product_type || 'standard',
      base_uom: String(editForm.base_uom || 'PCS'),
      is_active: editForm.is_active,
      sku: editForm.sku.trim(),
      variant_name: editForm.variant_name.trim(),
      retail_price: String(editForm.retail_price || '0'),
      wholesale_price: String(editForm.wholesale_price || '0'),
      cost_price: String(editForm.cost_price || '0'),
      barcodes,
      clear_category: !editForm.category_id,
      clear_brand: !editForm.brand_id,
    }
    if (editForm.multi_variant) {
      for (const field of ['sku', 'variant_name', 'retail_price', 'wholesale_price', 'cost_price', 'barcodes']) delete payload[field]
    } else if (editForm.variant_id) payload.variant_id = editForm.variant_id
    if (editForm.category_id) payload.category_id = String(editForm.category_id)
    if (editForm.brand_id) payload.brand_id = String(editForm.brand_id)

    const res = await api.put<any>(`/catalog/products/${editForm.id}`, payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to update product'
      return
    }
    isEditDrawerOpen.value = false
    showBanner('success', `Updated "${payload.name}".`)
    await fetchProducts()
  } catch (err: any) {
    drawerError.value = err?.message || 'Failed to update product'
  } finally {
    isSubmitting.value = false
  }
}

async function deleteProduct(product: any) {
  const res = await api.delete<any>(`/catalog/products/${product.id}`)
  if (res?.success) {
    showBanner('success', `Product "${product.name}" archived.`)
    await fetchProducts()
  } else {
    showBanner('error', res?.error?.message || 'Failed to archive product')
  }
}

async function manageUOM(product: any) {
  drawerError.value = ''
  isDetailDrawerOpen.value = false
  uomTargetProduct.value = product
  uomForm.uom_id = packUomOptions.value[0]?.value || ''
  uomForm.conversion_factor = '12'
  uomForm.custom_price = ''
  uomForm.barcode = ''
  isUomDrawerOpen.value = true

  const res = await api.get<any>(`/catalog/products/${product.id}`)
  if (res?.success && res.data) {
    uomTargetProduct.value = res.data
    uomForm.uom_id = packUomOptions.value[0]?.value || ''
  }
}

async function saveUomConversion() {
  if (!uomTargetProduct.value || !uomForm.uom_id) {
    drawerError.value = 'Please select a packaging UOM.'
    return
  }
  const factor = Number(uomForm.conversion_factor)
  if (!factor || factor <= 0) {
    drawerError.value = 'Conversion factor must be greater than zero.'
    return
  }
  isSubmitting.value = true
  drawerError.value = ''
  try {
    const payload: Record<string, any> = {
      uom_id: String(uomForm.uom_id),
      conversion_factor: String(uomForm.conversion_factor),
      barcode: uomForm.barcode.trim(),
    }
    if (uomForm.custom_price.trim()) {
      payload.custom_price = String(uomForm.custom_price.trim())
    }
    const res = await api.post<any>(`/catalog/products/${uomTargetProduct.value.id}/uoms`, payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to save UOM conversion'
      return
    }
    uomTargetProduct.value = res.data
    uomForm.custom_price = ''
    uomForm.barcode = ''
    showBanner('success', `Saved packaging UOM conversion for "${uomTargetProduct.value.name}".`)
    await fetchProducts()
  } finally {
    isSubmitting.value = false
  }
}

async function removeUomConversion(uomId: string) {
  if (!uomTargetProduct.value) return
  isSubmitting.value = true
  drawerError.value = ''
  try {
    const res = await api.delete<any>(`/catalog/products/${uomTargetProduct.value.id}/uoms/${uomId}`)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to remove UOM conversion'
      return
    }
    uomTargetProduct.value = res.data
    showBanner('success', 'Removed UOM packaging conversion.')
    await fetchProducts()
  } finally {
    isSubmitting.value = false
  }
}

function printBarcodes(product: any) {
  barcodeTargetProduct.value = product
  isBarcodeModalOpen.value = true
}

function triggerBrowserPrint() {
  if (typeof window !== 'undefined') {
    window.print()
  }
}

function viewLedger(product: any, explicitVariantId?: string) {
  const variantId = explicitVariantId || product.variants?.[0]?.id
  if (variantId) {
    router.push(`/inventory/ledger?variant_id=${variantId}`)
  } else {
    router.push('/inventory/ledger')
  }
}

function escapeCsvCell(val: unknown): string {
  const str = String(val ?? '')
  if (str.includes(',') || str.includes('"') || str.includes('\n')) {
    return `"${str.replaceAll('"', '""')}"`
  }
  return str
}

function exportCatalog() {
  if (products.value.length === 0) return
  const headers = [
    'Product Name',
    'SKU',
    'Variant',
    'Category',
    'Brand',
    'Base UOM',
    'Retail Price',
    'Wholesale Price',
    'Cost Price',
    'Branch Scoped Stock',
    'Org Total Stock',
    'Status',
    'Barcodes',
  ]
  const rows = products.value.map((p) => {
    const v = p.variants?.[0] || {}
    return [
      p.name,
      v.sku || '',
      v.variant_name || '',
      p.category_name || 'General',
      p.brand_name || '',
      p.base_uom || '',
      formatMoney(v.retail_price),
      formatMoney(v.wholesale_price),
      formatMoney(v.cost_price),
      p.total_stock ?? 0,
      p.org_total_stock ?? p.total_stock ?? 0,
      p.is_active ? 'Active' : 'Archived',
      Array.isArray(v.barcodes) ? v.barcodes.join('; ') : '',
    ]
  })
  const csv = [headers, ...rows].map((r) => r.map(escapeCsvCell).join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `invostar-catalog-${new Date().toISOString().slice(0, 10)}.csv`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

watch(
  () => [scopeToActiveBranch.value, authStore.activeBranch?.id],
  () => {
    fetchProducts()
    if (isDetailDrawerOpen.value && detailProduct.value) {
      viewProduct(detailProduct.value)
    }
  }
)

onMounted(async () => {
  await Promise.all([fetchLookups(), fetchProducts()])
})
</script>
