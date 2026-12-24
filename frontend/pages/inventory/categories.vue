<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Product Categories"
      subtitle="Organize products into hierarchical categories and subcategories"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Product Categories' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="primary"
          size="sm"
          icon="ri-add-line"
          @click="openCreateModal"
        >
          New Category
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
          <div class="w-10 h-10 rounded-lg bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-primary">
            <i class="ri-folder-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Total Categories</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ totalCategories }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 flex items-center justify-center text-emerald-600 dark:text-emerald-400">
            <i class="ri-checkbox-circle-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Active Categories</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ activeCategories }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-indigo-50 dark:bg-indigo-950/30 flex items-center justify-center text-indigo-600 dark:text-indigo-400">
            <i class="ri-node-tree text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Top-Level Groups</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ rootCategories }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-amber-50 dark:bg-amber-950/30 flex items-center justify-center text-amber-600 dark:text-amber-400">
            <i class="ri-price-tag-3-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Linked Products</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ totalLinkedProducts }}</div>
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
            placeholder="Search by category name or code..."
            prefix-icon="ri-search-line"
          />
        </div>

        <div class="flex items-center gap-4 justify-end">
          <div class="w-40">
            <BaseSelect
              v-model="selectedStatus"
              :options="statusOptions"
              :searchable="false"
              placeholder="All Statuses"
            />
          </div>
        </div>
      </div>

      <!-- Categories Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/50 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider font-medium">
            <tr>
              <th class="px-6 py-3">Category Name</th>
              <th class="px-6 py-3">Code</th>
              <th class="px-6 py-3">Parent Category</th>
              <th class="px-6 py-3">Linked Products</th>
              <th class="px-6 py-3">Status</th>
              <th class="px-6 py-3 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <!-- Loading Skeleton -->
            <tr v-if="isLoading" v-for="i in 5" :key="`skel-${i}`">
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-40" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-20" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-28" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-12" /></td>
              <td class="px-6 py-4"><BaseSkeleton class="h-4 w-16" /></td>
              <td class="px-6 py-4 text-right"><BaseSkeleton class="h-4 w-16 ml-auto" /></td>
            </tr>

            <!-- Empty State -->
            <tr v-else-if="filteredCategories.length === 0">
              <td colspan="6" class="px-6 py-12 text-center">
                <div class="flex flex-col items-center justify-center">
                  <div class="w-12 h-12 rounded-full bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-neutral-400 mb-2">
                    <i class="ri-folder-open-line text-2xl" />
                  </div>
                  <h3 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">No categories found</h3>
                  <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 max-w-sm">
                    {{ searchQuery ? 'Try adjusting your search terms or filters.' : 'Get started by creating your first product category.' }}
                  </p>
                  <BaseButton
                    v-if="!searchQuery"
                    variant="primary"
                    size="sm"
                    icon="ri-add-line"
                    class="mt-4"
                    @click="openCreateModal"
                  >
                    Add Category
                  </BaseButton>
                </div>
              </td>
            </tr>

            <!-- Category Rows -->
            <tr
              v-else
              v-for="cat in filteredCategories"
              :key="cat.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/40 transition-colors"
            >
              <td class="px-6 py-4">
                <div class="flex items-center gap-2">
                  <i
                    :class="[
                      cat.parent_category_id ? 'ri-corner-down-right-line text-neutral-400' : 'ri-folder-line text-[#766a7a]',
                      'text-base',
                    ]"
                  />
                  <span class="font-medium text-neutral-900 dark:text-neutral-100">
                    {{ cat.name }}
                  </span>
                </div>
              </td>
              <td class="px-6 py-4 font-mono text-[11px] text-neutral-600 dark:text-neutral-400">
                {{ cat.code }}
              </td>
              <td class="px-6 py-4 text-neutral-600 dark:text-neutral-300">
                <span v-if="cat.parent_name" class="inline-flex items-center gap-1">
                  <i class="ri-folder-2-line text-xs text-neutral-400" />
                  {{ cat.parent_name }}
                </span>
                <span v-else class="text-neutral-400 italic">None (Top-Level)</span>
              </td>
              <td class="px-6 py-4">
                <span class="inline-flex items-center gap-1 font-medium text-neutral-700 dark:text-neutral-300">
                  <i class="ri-price-tag-3-line text-xs text-neutral-400" />
                  {{ cat.product_count || 0 }} items
                </span>
              </td>
              <td class="px-6 py-4">
                <BaseBadge :variant="cat.is_active ? 'success' : 'neutral'" size="sm" dot>
                  {{ cat.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>
              <td class="px-6 py-4 text-right">
                <div class="flex items-center justify-end gap-2">
                  <button
                    type="button"
                    class="p-2 rounded-md text-neutral-500 hover:text-neutral-900 hover:bg-neutral-100 dark:hover:bg-neutral-800 dark:hover:text-neutral-200 transition-colors cursor-pointer"
                    title="Edit Category"
                    @click="openEditModal(cat)"
                  >
                    <i class="ri-edit-line text-sm" />
                  </button>
                  <button
                    type="button"
                    class="p-2 rounded-md text-rose-500 hover:text-rose-700 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition-colors cursor-pointer"
                    title="Delete Category"
                    @click="promptDeleteCategory(cat)"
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

    <!-- Create / Edit Category Drawer -->
    <BaseDrawer
      v-model="isModalOpen"
      :title="editingCategory ? 'Edit Product Category' : 'New Product Category'"
      :subtitle="editingCategory ? 'Update category metadata and hierarchy' : 'Create a new classification for inventory products'"
      size="md"
    >
      <form id="categoryForm" @submit.prevent="saveCategory" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Category Name"
            placeholder="e.g. Apparel, Dairy, Electronics"
            required
            :error="formErrors.name"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.code"
            label="Category Code"
            placeholder="e.g. CAT-APP (auto-generated if empty)"
            :error="formErrors.code"
          />
          <p class="text-[11px] text-neutral-500 dark:text-neutral-400 mt-1">
            Unique identifier for billing, receipt grouping, and reporting.
          </p>
        </div>

        <div>
          <BaseSelect
            v-model="modalForm.parent_category_id"
            label="Parent Category (Optional)"
            placeholder="None (Top-Level Category)"
            :options="parentCategoryOptions"
          />
        </div>

        <div class="pt-2">
          <BaseToggle
            v-model="modalForm.is_active"
            label="Category Active"
            hint="Active categories are visible to cashiers in POS and searchable in product forms"
          />
        </div>
      </form>

      <template #footer>
        <BaseButton
          variant="outline"
          size="sm"
          :disabled="isSaving"
          @click="isModalOpen = false"
        >
          Cancel
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          :loading="isSaving"
          form="categoryForm"
          type="submit"
        >
          {{ editingCategory ? 'Save Changes' : 'Create Category' }}
        </BaseButton>
      </template>
    </BaseDrawer>

    <!-- Delete Confirmation Dialog -->
    <BaseConfirmDialog
      v-model="isConfirmOpen"
      title="Delete Product Category"
      :message="`Are you sure you want to delete '${categoryToDelete?.name}'? This action cannot be reversed.`"
      variant="danger"
      confirm-text="Delete Category"
      cancel-text="Cancel"
      :loading="isDeleting"
      @confirm="executeDelete"
      @cancel="isConfirmOpen = false"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'

definePageMeta({
  layout: 'default',
})

interface Category {
  id: string
  organization_id?: string
  parent_category_id?: string | null
  parent_name?: string
  name: string
  code: string
  is_active: boolean
  product_count: number
  created_at?: string
}

const api = useApi()

const categories = ref<Category[]>([])
const isLoading = ref(true)
const isSaving = ref(false)
const isDeleting = ref(false)

const searchQuery = ref('')
const selectedStatus = ref<'all' | 'active' | 'inactive'>('all')

const statusOptions = [
  { value: 'all', label: 'All Statuses' },
  { value: 'active', label: 'Active Only' },
  { value: 'inactive', label: 'Inactive Only' },
]

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)

// Modal State
const isModalOpen = ref(false)
const editingCategory = ref<Category | null>(null)
const modalForm = ref({
  name: '',
  code: '',
  parent_category_id: '' as string | null,
  is_active: true,
})
const formErrors = ref<Record<string, string>>({})

// Delete Dialog State
const isConfirmOpen = ref(false)
const categoryToDelete = ref<Category | null>(null)

// KPI Computations
const totalCategories = computed(() => categories.value.length)
const activeCategories = computed(() => categories.value.filter(c => c.is_active).length)
const rootCategories = computed(() => categories.value.filter(c => !c.parent_category_id).length)
const totalLinkedProducts = computed(() => categories.value.reduce((acc, c) => acc + (c.product_count || 0), 0))

// Filtered List
const filteredCategories = computed(() => {
  return categories.value.filter(c => {
    // Status filter
    if (selectedStatus.value === 'active' && !c.is_active) return false
    if (selectedStatus.value === 'inactive' && c.is_active) return false

    // Search filter
    if (searchQuery.value.trim()) {
      const q = searchQuery.value.toLowerCase().trim()
      const matchName = c.name.toLowerCase().includes(q)
      const matchCode = c.code.toLowerCase().includes(q)
      const matchParent = (c.parent_name || '').toLowerCase().includes(q)
      if (!matchName && !matchCode && !matchParent) return false
    }

    return true
  })
})

// Options for parent category selection (excluding current editing category to prevent self-parenting)
const parentCategoryOptions = computed(() => {
  const currentId = editingCategory.value?.id
  const opts = [{ value: '', label: 'None (Top-Level Category)' }]
  categories.value
    .filter(c => c.id !== currentId)
    .forEach(c => {
      opts.push({
        value: c.id,
        label: c.name,
      })
    })
  return opts
})

async function fetchCategories() {
  isLoading.value = true
  try {
    const res = await api.get<Category[]>('/catalog/categories?include_inactive=true')
    if (res?.success && Array.isArray(res.data)) {
      categories.value = res.data
    } else {
      categories.value = []
    }
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err?.message || 'Failed to load categories',
    }
  } finally {
    isLoading.value = false
  }
}

function openCreateModal() {
  editingCategory.value = null
  modalForm.value = {
    name: '',
    code: '',
    parent_category_id: '',
    is_active: true,
  }
  formErrors.value = {}
  isModalOpen.value = true
}

function openEditModal(cat: Category) {
  editingCategory.value = cat
  modalForm.value = {
    name: cat.name,
    code: cat.code,
    parent_category_id: cat.parent_category_id || '',
    is_active: cat.is_active,
  }
  formErrors.value = {}
  isModalOpen.value = true
}

async function saveCategory() {
  formErrors.value = {}
  if (!modalForm.value.name.trim()) {
    formErrors.value.name = 'Category name is required'
    return
  }

  isSaving.value = true
  feedbackBanner.value = null

  const payload = {
    name: modalForm.value.name.trim(),
    code: modalForm.value.code.trim() || undefined,
    parent_category_id: modalForm.value.parent_category_id || null,
    is_active: modalForm.value.is_active,
  }

  try {
    if (editingCategory.value) {
      const res = await api.put<Category>(`/catalog/categories/${editingCategory.value.id}`, payload)
      if (res?.success) {
        feedbackBanner.value = {
          type: 'success',
          message: `Category '${payload.name}' updated successfully.`,
        }
        isModalOpen.value = false
        await fetchCategories()
      } else {
        feedbackBanner.value = {
          type: 'error',
          message: res?.error?.message || 'Failed to update category',
        }
      }
    } else {
      const res = await api.post<Category>('/catalog/categories', payload)
      if (res?.success) {
        feedbackBanner.value = {
          type: 'success',
          message: `Category '${payload.name}' created successfully.`,
        }
        isModalOpen.value = false
        await fetchCategories()
      } else {
        feedbackBanner.value = {
          type: 'error',
          message: res?.error?.message || 'Failed to create category',
        }
      }
    }
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err?.message || 'Failed to save category',
    }
  } finally {
    isSaving.value = false
  }
}

function promptDeleteCategory(cat: Category) {
  categoryToDelete.value = cat
  isConfirmOpen.value = true
}

async function executeDelete() {
  if (!categoryToDelete.value) return

  isDeleting.value = true
  feedbackBanner.value = null

  try {
    const res = await api.delete(`/catalog/categories/${categoryToDelete.value.id}`)
    if (res?.success) {
      feedbackBanner.value = {
        type: 'success',
        message: `Category '${categoryToDelete.value.name}' deleted successfully.`,
      }
      isConfirmOpen.value = false
      categoryToDelete.value = null
      await fetchCategories()
    } else {
      feedbackBanner.value = {
        type: 'error',
        message: res?.error?.message || 'Failed to delete category',
      }
      isConfirmOpen.value = false
    }
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err?.message || 'Failed to delete category',
    }
    isConfirmOpen.value = false
  } finally {
    isDeleting.value = false
  }
}

onMounted(() => {
  fetchCategories()
})
</script>
