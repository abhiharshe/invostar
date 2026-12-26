<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Product Groups & Combos"
      subtitle="Assemble multi-item bundles, combos, and bill of materials (BOM) with automatic stock deduction"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Product Groups & Combos' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="primary"
          size="sm"
          icon="ri-add-line"
          @click="openCreateDrawer"
        >
          New Product Group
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

    <!-- Summary KPI Cards -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-[#766a7a] dark:text-[#a093a4]">
            <i class="ri-shapes-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Total Groups</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ groups.length }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 flex items-center justify-center text-emerald-600 dark:text-emerald-400">
            <i class="ri-checkbox-circle-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Active Combos</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ activeGroupsCount }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-indigo-50 dark:bg-indigo-950/30 flex items-center justify-center text-indigo-600 dark:text-indigo-400">
            <i class="ri-stack-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Auto-Explode POS</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ autoExplodeCount }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-amber-50 dark:bg-amber-950/30 flex items-center justify-center text-amber-600 dark:text-amber-400">
            <i class="ri-archive-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Ready to Assemble</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ totalAssemblableUnits }}</div>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Filters & Search Toolbar -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full sm:w-80">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search by combo name or SKU..."
            prefix-icon="ri-search-line"
          />
        </div>

        <div class="flex items-center gap-4 justify-end flex-wrap">
          <div class="w-36">
            <BaseSelect
              v-model="selectedType"
              :options="typeOptions"
              :searchable="false"
              placeholder="All Types"
            />
          </div>
          <div class="w-36">
            <BaseSelect
              v-model="selectedStatus"
              :options="statusOptions"
              :searchable="false"
              placeholder="All Statuses"
            />
          </div>
        </div>
      </div>

      <!-- Groups Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/50 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider font-medium">
            <tr>
              <th class="px-6 py-3">Group Name & Type</th>
              <th class="px-6 py-3">SKU</th>
              <th class="px-6 py-3">Components</th>
              <th class="px-6 py-3">Pricing & Cost</th>
              <th class="px-6 py-3">Assemblable Stock</th>
              <th class="px-6 py-3">POS Deduction</th>
              <th class="px-6 py-3">Status</th>
              <th class="px-6 py-3 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <!-- Loading Skeleton -->
            <tr v-if="isLoading" v-for="i in 5" :key="`skel-${i}`">
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-44" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-24" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-20" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-28" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-16" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-20" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-16" /></td>
              <td class="px-6 py-4 text-right"><BaseSkeleton class="h-4 w-16 ml-auto" /></td>
            </tr>

            <!-- Empty State -->
            <tr v-else-if="filteredGroups.length === 0">
              <td colspan="8" class="px-6 py-12 text-center">
                <div class="flex flex-col items-center justify-center">
                  <div class="w-12 h-12 rounded-full bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-neutral-400 mb-2">
                    <i class="ri-shapes-line text-2xl" />
                  </div>
                  <h3 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">No product groups found</h3>
                  <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 max-w-sm">
                    {{ searchQuery ? 'Try adjusting your search terms or filters.' : 'Combine individual products into sellable bundles, combos, or bill of materials recipes.' }}
                  </p>
                  <BaseButton
                    v-if="!searchQuery"
                    variant="primary"
                    size="sm"
                    icon="ri-add-line"
                    class="mt-4"
                    @click="openCreateDrawer"
                  >
                    Add Product Group
                  </BaseButton>
                </div>
              </td>
            </tr>

            <!-- Data Rows -->
            <tr
              v-else
              v-for="grp in filteredGroups"
              :key="grp.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/40 transition-colors"
            >
              <td class="px-6 py-4">
                <div class="flex items-start gap-3">
                  <div class="w-8 h-8 rounded-lg bg-[#766a7a]/10 dark:bg-[#766a7a]/20 flex items-center justify-center text-[#766a7a] dark:text-[#a093a4] shrink-0 mt-0.5">
                    <i :class="[groupTypeIcon(grp.group_type), 'text-base']" />
                  </div>
                  <div>
                    <div class="font-medium text-neutral-900 dark:text-neutral-100 flex items-center gap-2">
                      {{ grp.name }}
                      <BaseBadge :variant="groupTypeBadgeVariant(grp.group_type)">
                        {{ formatGroupType(grp.group_type) }}
                      </BaseBadge>
                    </div>
                    <p v-if="grp.description" class="text-[11px] text-neutral-500 truncate max-w-xs mt-0.5">
                      {{ grp.description }}
                    </p>
                  </div>
                </div>
              </td>

              <td class="px-6 py-4 font-mono text-[11px] text-neutral-600 dark:text-neutral-400">
                {{ grp.product_sku || '-' }}
              </td>

              <td class="px-6 py-4">
                <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-neutral-100 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300">
                  <i class="ri-list-check-2 text-xs text-[#766a7a]" />
                  {{ grp.total_components || 0 }} items
                </span>
              </td>

              <td class="px-6 py-4">
                <div>
                  <div class="font-semibold text-neutral-900 dark:text-neutral-100">
                    {{ money(grp.calculated_price) }}
                  </div>
                  <div class="text-[11px] text-neutral-500">
                    Cost: {{ money(grp.calculated_cost) }}
                  </div>
                </div>
              </td>

              <td class="px-6 py-4">
                <span
                  :class="[
                    'inline-flex items-center gap-1 font-medium text-xs',
                    Number(grp.max_assemblable_qty) > 10
                      ? 'text-emerald-600 dark:text-emerald-400'
                      : Number(grp.max_assemblable_qty) > 0
                        ? 'text-amber-600 dark:text-amber-400'
                        : 'text-rose-600 dark:text-rose-400',
                  ]"
                >
                  <i class="ri-box-3-line text-xs" />
                  {{ grp.max_assemblable_qty || 0 }} available
                </span>
              </td>

              <td class="px-6 py-4">
                <BaseBadge :variant="grp.auto_explode_in_pos ? 'success' : 'neutral'">
                  {{ grp.auto_explode_in_pos ? 'Auto Explodes' : 'Single Item' }}
                </BaseBadge>
              </td>

              <td class="px-6 py-4">
                <BaseBadge :variant="grp.is_active ? 'success' : 'neutral'">
                  {{ grp.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>

              <td class="px-6 py-4 text-right">
                <div class="flex items-center justify-end gap-1">
                  <button
                    type="button"
                    class="p-1.5 rounded hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                    title="View BOM Details"
                    @click="viewDetails(grp)"
                  >
                    <i class="ri-eye-line text-sm" />
                  </button>
                  <button
                    type="button"
                    class="p-1.5 rounded hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                    title="Edit Group"
                    @click="editGroup(grp)"
                  >
                    <i class="ri-edit-line text-sm" />
                  </button>
                  <button
                    type="button"
                    class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 transition-colors"
                    title="Delete Group"
                    @click="promptDeleteGroup(grp)"
                  >
                    <i class="ri-delete-bin-line text-sm" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create / Edit Product Group Drawer -->
    <BaseDrawer
      v-model="isFormModalOpen"
      :title="isEditing ? 'Edit Product Group / Combo' : 'New Product Group / Combo'"
      :subtitle="isEditing ? 'Update group configuration and recipe components' : 'Configure composite bundle, pricing, and component items'"
      size="xl"
      @update:model-value="handleFormClose"
    >
      <form class="space-y-6" @submit.prevent="saveGroup">
        <!-- Error Banner -->
        <div
          v-if="formError"
          class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 flex items-center gap-2 text-xs text-rose-700 dark:text-rose-300"
        >
          <i class="ri-error-warning-line text-base shrink-0" />
          <span>{{ formError }}</span>
        </div>

        <!-- Section 1: Basic Information -->
        <div class="space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800 pb-2">
            1. Group Specification
          </h4>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="groupForm.name"
              label="Group / Combo Name"
              placeholder="e.g. Gamer Bundle Special"
              required
            />
            <BaseInput
              v-model="groupForm.sku"
              label="Bundle SKU"
              placeholder="e.g. GRP-GAMER-01"
              :disabled="isEditing"
            />
          </div>

          <BaseTextarea
            v-model="groupForm.description"
            label="Description (Optional)"
            placeholder="Provide customer-facing or internal recipe details"
            rows="2"
          />

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <BaseSelect
              v-model="groupForm.group_type"
              label="Group Type"
              :options="groupTypeFormOptions"
              :searchable="false"
              required
            />
            <BaseSelect
              v-model="groupForm.pricing_type"
              label="Pricing Model"
              :options="pricingModelOptions"
              :searchable="false"
              required
            />
            <BaseInput
              v-model="groupForm.fixed_retail_price"
              type="number"
              :label="withCurrency('Selling Price')"
              placeholder="0.00"
              required
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
            <label class="flex items-center gap-3 p-3 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-900/50 cursor-pointer">
              <input
                v-model="groupForm.auto_explode_in_pos"
                type="checkbox"
                class="rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a]"
              />
              <div>
                <span class="text-xs font-medium text-neutral-900 dark:text-neutral-100">Auto-Explode in POS</span>
                <p class="text-[11px] text-neutral-500">Automatically deduct individual component stocks during checkout</p>
              </div>
            </label>

            <label class="flex items-center gap-3 p-3 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-900/50 cursor-pointer">
              <input
                v-model="groupForm.is_active"
                type="checkbox"
                class="rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a]"
              />
              <div>
                <span class="text-xs font-medium text-neutral-900 dark:text-neutral-100">Active Status</span>
                <p class="text-[11px] text-neutral-500">Available for sale in POS terminal and sales invoicing</p>
              </div>
            </label>
          </div>
        </div>

        <!-- Section 2: Component Recipe Items (BOM) -->
        <div class="space-y-4">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-2">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">
              2. Recipe Components ({{ groupForm.items.length }})
            </h4>
            <BaseButton
              type="button"
              variant="outline"
              size="sm"
              icon="ri-add-line"
              @click="addComponentRow"
            >
              Add Component
            </BaseButton>
          </div>

          <div class="space-y-3">
            <div
              v-for="(item, idx) in groupForm.items"
              :key="idx"
              class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/40 dark:bg-neutral-900/40 flex flex-col sm:flex-row items-end gap-3"
            >
              <!-- Component Product Selector -->
              <div class="w-full sm:flex-1">
                <BaseSelect
                  v-model="item.component_product_id"
                  label="Component Product"
                  :options="availableProductOptions"
                  placeholder="Select product..."
                  @update:model-value="onComponentProductSelected(item)"
                />
              </div>

              <!-- Component Quantity -->
              <div class="w-full sm:w-28">
                <BaseInput
                  v-model="item.quantity"
                  type="number"
                  label="Quantity"
                  min="0.001"
                  step="any"
                  required
                />
              </div>

              <!-- Cost Share % -->
              <div class="w-full sm:w-28">
                <BaseInput
                  v-model="item.unit_cost_share_pct"
                  type="number"
                  label="Cost Share %"
                  min="0"
                  max="100"
                />
              </div>

              <!-- Remove Row Button -->
              <div class="pb-1">
                <button
                  type="button"
                  class="p-2 rounded hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 transition-colors"
                  title="Remove Component"
                  @click="removeComponentRow(idx)"
                >
                  <i class="ri-delete-bin-line text-base" />
                </button>
              </div>
            </div>
          </div>

          <!-- Live Recipe Totals -->
          <div class="p-4 rounded-lg bg-neutral-100 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 flex flex-col sm:flex-row sm:items-center justify-between gap-4 text-xs">
            <div>
              <span class="text-neutral-500">Component Assembly Cost:</span>
              <span class="font-semibold text-neutral-900 dark:text-neutral-100 ml-1">
                {{ money(computedLiveCost) }}
              </span>
            </div>
            <div>
              <span class="text-neutral-500">Regular Retail Sum:</span>
              <span class="font-semibold text-neutral-900 dark:text-neutral-100 ml-1">
                {{ money(computedLiveRegularPrice) }}
              </span>
            </div>
            <div>
              <span class="text-neutral-500">Estimated Margin:</span>
              <span class="font-semibold text-emerald-600 dark:text-emerald-400 ml-1">
                {{ computedMarginPercent }}%
              </span>
            </div>
          </div>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2 w-full">
          <BaseButton variant="outline" size="sm" @click="handleFormClose">
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSaving"
            @click="saveGroup"
          >
            {{ isEditing ? 'Update Group' : 'Create Group' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- View Details Drawer -->
    <BaseDrawer
      v-model="isDetailModalOpen"
      :title="selectedDetailGroup?.name || 'Group Details'"
      subtitle="Complete Bill of Materials (BOM) breakdown and component inventory levels"
      size="lg"
      @update:model-value="isDetailModalOpen = false"
    >
      <div v-if="selectedDetailGroup" class="space-y-6">
        <!-- Group Overview Grid -->
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 p-4 rounded-lg bg-neutral-50 dark:bg-neutral-900/50 border border-neutral-200 dark:border-neutral-800 text-xs">
          <div>
            <div class="text-neutral-400 font-medium">SKU</div>
            <div class="font-mono text-neutral-900 dark:text-neutral-100 mt-0.5">{{ selectedDetailGroup.product_sku || '-' }}</div>
          </div>
          <div>
            <div class="text-neutral-400 font-medium">Group Type</div>
            <div class="font-medium text-neutral-900 dark:text-neutral-100 mt-0.5 capitalize">{{ selectedDetailGroup.group_type }}</div>
          </div>
          <div>
            <div class="text-neutral-400 font-medium">Selling Price</div>
            <div class="font-semibold text-[#766a7a] dark:text-[#a093a4] mt-0.5">{{ money(selectedDetailGroup.calculated_price) }}</div>
          </div>
          <div>
            <div class="text-neutral-400 font-medium">Max Assemblable</div>
            <div class="font-semibold text-emerald-600 dark:text-emerald-400 mt-0.5">{{ selectedDetailGroup.max_assemblable_qty || 0 }} units</div>
          </div>
        </div>

        <!-- Recipe Components Table -->
        <div class="space-y-2">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">
            Constituent Components ({{ selectedDetailGroup.items?.length || 0 }})
          </h4>

          <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 font-medium">
                <tr>
                  <th class="p-3">Component</th>
                  <th class="p-3">SKU</th>
                  <th class="p-3">Required Qty</th>
                  <th class="p-3">Unit Cost</th>
                  <th class="p-3">Stock Available</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                <tr
                  v-for="(comp, cIdx) in selectedDetailGroup.items"
                  :key="cIdx"
                  class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30"
                >
                  <td class="p-3 font-medium text-neutral-900 dark:text-neutral-100">
                    {{ comp.component_product_name }}
                  </td>
                  <td class="p-3 font-mono text-[11px] text-neutral-600 dark:text-neutral-400">
                    {{ comp.component_sku }}
                  </td>
                  <td class="p-3 font-medium">
                    {{ comp.quantity }} {{ comp.uom_code || 'PCS' }}
                  </td>
                  <td class="p-3 text-neutral-600 dark:text-neutral-400">
                    {{ money(comp.component_cost_price) }}
                  </td>
                  <td class="p-3">
                    <span
                      :class="[
                        'font-medium text-xs',
                        Number(comp.component_stock_on_hand) > 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400',
                      ]"
                    >
                      {{ comp.component_stock_on_hand }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex justify-end w-full">
          <BaseButton variant="outline" size="sm" @click="isDetailModalOpen = false">
            Close
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Delete Confirmation Dialog -->
    <BaseConfirmDialog
      v-model="isDeleteModalOpen"
      title="Delete Product Group"
      :message="`Are you sure you want to delete '${groupToDelete?.name}'? The constituent components will remain in catalog, but the combo package will be removed.`"
      confirm-text="Delete Group"
      confirm-variant="danger"
      :loading="isDeleting"
      @confirm="executeDeleteGroup"
    />
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseTextarea from '~/components/common/BaseTextarea.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

definePageMeta({
  layout: 'default',
})

const api = useApi()

const isLoading = ref(true)
const isSaving = ref(false)
const isDeleting = ref(false)

const groups = ref<any[]>([])
const catalogProducts = ref<any[]>([])

const searchQuery = ref('')
const selectedType = ref<string | number>('')
const selectedStatus = ref<string | number>('all')

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const formError = ref('')

// Form state
const isFormModalOpen = ref(false)
const isEditing = ref(false)
const editingGroupID = ref('')

const groupForm = reactive({
  name: '',
  sku: '',
  description: '',
  group_type: 'combo',
  pricing_type: 'fixed',
  fixed_retail_price: '0.00',
  discount_percentage: '0.00',
  auto_explode_in_pos: true,
  is_active: true,
  items: [] as Array<{
    component_product_id: string
    component_variant_id: string
    quantity: string
    unit_cost_share_pct: string
  }>,
})

// Detail & Delete state
const isDetailModalOpen = ref(false)
const selectedDetailGroup = ref<any | null>(null)
const isDeleteModalOpen = ref(false)
const groupToDelete = ref<any | null>(null)

const typeOptions: SelectOption[] = [
  { label: 'All Types', value: '' },
  { label: 'Combo', value: 'combo' },
  { label: 'Packaged Bundle', value: 'bundle' },
  { label: 'Assembly (BOM)', value: 'assembly' },
]

const statusOptions: SelectOption[] = [
  { label: 'All Statuses', value: 'all' },
  { label: 'Active', value: 'active' },
  { label: 'Inactive', value: 'inactive' },
]

const groupTypeFormOptions: SelectOption[] = [
  { label: 'Combo Product', value: 'combo' },
  { label: 'Packaged Bundle', value: 'bundle' },
  { label: 'Assembly Recipe (BOM)', value: 'assembly' },
]

const pricingModelOptions: SelectOption[] = [
  { label: 'Fixed Price', value: 'fixed' },
  { label: 'Sum of Components', value: 'sum' },
]

// Computed KPI metrics
const activeGroupsCount = computed(() => {
  return groups.value.filter((g) => g.is_active).length
})

const autoExplodeCount = computed(() => {
  return groups.value.filter((g) => g.auto_explode_in_pos).length
})

const totalAssemblableUnits = computed(() => {
  return groups.value.reduce((acc, g) => acc + (Number(g.max_assemblable_qty) || 0), 0)
})

const availableProductOptions = computed<SelectOption[]>(() => {
  return catalogProducts.value
    .filter((p) => p.product_type !== 'composite') // Exclude composites to prevent recursion
    .map((p) => ({
      label: `${p.name} (${p.variants?.[0]?.sku || 'No SKU'})`,
      value: p.id,
    }))
})

const filteredGroups = computed(() => {
  return groups.value.filter((g) => {
    if (searchQuery.value) {
      const q = searchQuery.value.toLowerCase()
      const matchName = g.name?.toLowerCase().includes(q)
      const matchSku = g.product_sku?.toLowerCase().includes(q)
      if (!matchName && !matchSku) return false
    }
    if (selectedType.value && g.group_type !== selectedType.value) {
      return false
    }
    if (selectedStatus.value === 'active' && !g.is_active) {
      return false
    }
    if (selectedStatus.value === 'inactive' && g.is_active) {
      return false
    }
    return true
  })
})

// Real-time live totals calculation in form
const computedLiveCost = computed(() => {
  let cost = 0
  for (const item of groupForm.items) {
    const prod = catalogProducts.value.find((p) => p.id === item.component_product_id)
    if (prod && prod.variants?.[0]?.cost_price) {
      cost += Number(prod.variants[0].cost_price) * (Number(item.quantity) || 1)
    }
  }
  return cost
})

const computedLiveRegularPrice = computed(() => {
  let price = 0
  for (const item of groupForm.items) {
    const prod = catalogProducts.value.find((p) => p.id === item.component_product_id)
    if (prod && prod.variants?.[0]?.retail_price) {
      price += Number(prod.variants[0].retail_price) * (Number(item.quantity) || 1)
    }
  }
  return price
})

const computedMarginPercent = computed(() => {
  const selling = Number(groupForm.fixed_retail_price) || 0
  const cost = computedLiveCost.value
  if (selling <= 0 || cost <= 0) return 0
  return Math.round(((selling - cost) / selling) * 100)
})

function formatGroupType(type: string): string {
  switch (type) {
    case 'combo':
      return 'Combo'
    case 'bundle':
      return 'Bundle'
    case 'assembly':
      return 'Assembly'
    default:
      return type || 'Group'
  }
}

function groupTypeBadgeVariant(type: string): 'primary' | 'success' | 'warning' | 'neutral' {
  switch (type) {
    case 'combo':
      return 'primary'
    case 'bundle':
      return 'success'
    case 'assembly':
      return 'warning'
    default:
      return 'neutral'
  }
}

function groupTypeIcon(type: string): string {
  switch (type) {
    case 'combo':
      return 'ri-shapes-line'
    case 'bundle':
      return 'ri-box-3-line'
    case 'assembly':
      return 'ri-tools-line'
    default:
      return 'ri-stack-line'
  }
}

async function fetchGroups() {
  isLoading.value = true
  try {
    const [groupsRes, prodsRes] = await Promise.all([
      api.get<any[]>('/api/v1/catalog/groups'),
      api.get<any[]>('/api/v1/catalog/products'),
    ])
    groups.value = groupsRes.data || []
    catalogProducts.value = prodsRes.data || []
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err.message || 'Failed to fetch product groups',
    }
  } finally {
    isLoading.value = false
  }
}

function addComponentRow() {
  groupForm.items.push({
    component_product_id: '',
    component_variant_id: '',
    quantity: '1',
    unit_cost_share_pct: '0',
  })
}

function removeComponentRow(idx: number) {
  groupForm.items.splice(idx, 1)
}

function onComponentProductSelected(item: any) {
  const prod = catalogProducts.value.find((p) => p.id === item.component_product_id)
  if (prod && prod.variants?.length > 0) {
    item.component_variant_id = prod.variants[0].id
  }
}

function openCreateDrawer() {
  isEditing.value = false
  editingGroupID.value = ''
  formError.value = ''
  groupForm.name = ''
  groupForm.sku = ''
  groupForm.description = ''
  groupForm.group_type = 'combo'
  groupForm.pricing_type = 'fixed'
  groupForm.fixed_retail_price = '29.99'
  groupForm.discount_percentage = '0.00'
  groupForm.auto_explode_in_pos = true
  groupForm.is_active = true
  groupForm.items = [
    {
      component_product_id: '',
      component_variant_id: '',
      quantity: '1',
      unit_cost_share_pct: '50',
    },
  ]
  isFormModalOpen.value = true
}

async function viewDetails(grp: any) {
  try {
    const res = await api.get<any>(`/api/v1/catalog/groups/${grp.id}`)
    selectedDetailGroup.value = res.data
    isDetailModalOpen.value = true
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: 'Failed to load group details: ' + err.message,
    }
  }
}

async function editGroup(grp: any) {
  try {
    const res = await api.get<any>(`/api/v1/catalog/groups/${grp.id}`)
    const data = res.data
    isEditing.value = true
    editingGroupID.value = grp.id
    formError.value = ''

    groupForm.name = data.name
    groupForm.sku = data.product_sku
    groupForm.description = data.description || ''
    groupForm.group_type = data.group_type
    groupForm.pricing_type = data.pricing_type
    groupForm.fixed_retail_price = String(data.calculated_price || '0.00')
    groupForm.discount_percentage = String(data.discount_percentage || '0.00')
    groupForm.auto_explode_in_pos = data.auto_explode_in_pos
    groupForm.is_active = data.is_active

    groupForm.items = (data.items || []).map((it: any) => ({
      component_product_id: it.component_product_id,
      component_variant_id: it.component_variant_id,
      quantity: String(it.quantity || '1'),
      unit_cost_share_pct: String(it.unit_cost_share_pct || '0'),
    }))

    if (groupForm.items.length === 0) {
      addComponentRow()
    }

    isFormModalOpen.value = true
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: 'Failed to load group for editing: ' + err.message,
    }
  }
}

function handleFormClose() {
  isFormModalOpen.value = false
  formError.value = ''
}

async function saveGroup() {
  if (!groupForm.name.trim()) {
    formError.value = 'Group name is required'
    return
  }
  const validItems = groupForm.items.filter((it) => it.component_product_id)
  if (validItems.length === 0) {
    formError.value = 'At least one valid component item must be selected'
    return
  }

  isSaving.value = true
  formError.value = ''

  try {
    const payload = {
      name: groupForm.name.trim(),
      sku: groupForm.sku.trim(),
      description: groupForm.description.trim(),
      group_type: groupForm.group_type,
      pricing_type: groupForm.pricing_type,
      fixed_retail_price: groupForm.fixed_retail_price,
      discount_percentage: groupForm.discount_percentage,
      auto_explode_in_pos: groupForm.auto_explode_in_pos,
      is_active: groupForm.is_active,
      items: validItems.map((it) => ({
        component_product_id: it.component_product_id,
        component_variant_id: it.component_variant_id,
        quantity: it.quantity,
        unit_cost_share_pct: it.unit_cost_share_pct || '0',
      })),
    }

    if (isEditing.value) {
      await api.put(`/api/v1/catalog/groups/${editingGroupID.value}`, payload)
      feedbackBanner.value = {
        type: 'success',
        message: `Product group '${groupForm.name}' updated successfully`,
      }
    } else {
      await api.post('/api/v1/catalog/groups', payload)
      feedbackBanner.value = {
        type: 'success',
        message: `Product group '${groupForm.name}' created successfully`,
      }
    }

    isFormModalOpen.value = false
    fetchGroups()
  } catch (err: any) {
    formError.value = err.data?.message || err.message || 'Failed to save product group'
  } finally {
    isSaving.value = false
  }
}

function promptDeleteGroup(grp: any) {
  groupToDelete.value = grp
  isDeleteModalOpen.value = true
}

async function executeDeleteGroup() {
  if (!groupToDelete.value) return
  isDeleting.value = true
  try {
    await api.delete(`/api/v1/catalog/groups/${groupToDelete.value.id}`)
    feedbackBanner.value = {
      type: 'success',
      message: `Product group '${groupToDelete.value.name}' deleted successfully`,
    }
    isDeleteModalOpen.value = false
    groupToDelete.value = null
    fetchGroups()
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err.data?.message || err.message || 'Failed to delete product group',
    }
  } finally {
    isDeleting.value = false
  }
}

onMounted(() => {
  fetchGroups()
})
</script>
