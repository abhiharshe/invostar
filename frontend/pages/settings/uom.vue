<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Units of Measure (UOM) Engine
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Configure packaging hierarchies, base reference units, continuous decimals, and discrete piece conversions
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        Add Unit of Measure
      </BaseButton>
    </div>

    <p v-if="errorMsg && !isModalOpen" class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-800 dark:text-rose-300">
      {{ errorMsg }}
    </p>

    <!-- Feedback Message -->
    <div
      v-if="feedbackMsg"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ feedbackMsg }}</span>
    </div>

    <!-- UOM Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Category</th>
              <th class="py-4 px-6 font-medium">Unit Name</th>
              <th class="py-4 px-6 font-medium">Symbol</th>
              <th class="py-4 px-6 font-medium">Type</th>
              <th class="py-4 px-6 font-medium">Conversion Rate</th>
              <th class="py-4 px-6 font-medium">Decimal Precision</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="8" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr v-else-if="uoms.length === 0">
              <td colspan="8" class="py-8 text-center text-neutral-400">
                <i class="ri-scales-3-line text-3xl mb-2 block" />
                <span>No units configured yet.</span>
              </td>
            </tr>
            <tr
              v-for="u in uoms"
              :key="u.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <span class="inline-flex items-center gap-1.5">
                  <i class="ri-scales-3-line text-primary" />
                  {{ u.category_name }}
                </span>
              </td>
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                {{ u.name }}
              </td>
              <td class="py-4 px-6 font-mono text-xs text-neutral-600 dark:text-neutral-400">
                {{ u.symbol }}
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="u.is_base_unit ? 'primary' : 'neutral'" size="sm">
                  {{ u.is_base_unit ? 'Base Reference' : (u.is_discrete ? 'Discrete Piece' : 'Continuous') }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400 font-mono">
                1 {{ u.symbol }} = {{ u.conversion_rate }} Base
              </td>
              <td class="py-4 px-6 text-neutral-500 font-mono">
                {{ u.decimal_places }} decimals
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="u.is_active ? 'success' : 'neutral'" size="sm" dot>
                  {{ u.is_active ? 'Active' : 'Disabled' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-right whitespace-nowrap">
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors cursor-pointer"
                  title="Edit Unit"
                  @click="openEditModal(u)"
                >
                  <i class="ri-edit-line text-base" />
                </button>
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors cursor-pointer"
                  title="Delete Unit"
                  @click="confirmDelete(u)"
                >
                  <i class="ri-delete-bin-line text-base" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Drawer -->
    <BaseDrawer
      v-model="isModalOpen"
      :title="editingId ? 'Edit Unit of Measure' : 'Create Unit of Measure'"
      size="md"
    >
      <form @submit.prevent="saveUOM" class="space-y-4">
        <p v-if="errorMsg" class="text-xs text-rose-600 dark:text-rose-400">{{ errorMsg }}</p>
        <div>
          <BaseInput
            v-model="modalForm.category_name"
            label="Category (e.g. Weight, Volume, Piece, Packaging)"
            required
            placeholder="e.g. Weight"
            prefix-icon="ri-folder-line"
            :disabled="!!editingId"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Unit Name"
            required
            placeholder="e.g. Kilogram, Box of 12, Litre"
            prefix-icon="ri-scales-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.symbol"
            label="Symbol / Abbreviation"
            required
            placeholder="e.g. kg, box-12, L"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <BaseInput
              v-model.number="modalForm.conversion_rate"
              label="Conversion Multiplier"
              type="number"
              step="0.0001"
              required
              hint="Multiplier to base unit"
            />
          </div>

          <div>
            <BaseInput
              v-model.number="modalForm.decimal_places"
              label="Decimal Precision"
              type="number"
              min="0"
              max="4"
              required
              hint="0 for discrete items"
            />
          </div>
        </div>

        <div class="space-y-2 pt-2 border-t border-neutral-100 dark:border-neutral-800">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_base_unit"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs text-neutral-700 dark:text-neutral-300">Set as Base Reference Unit for this Category</span>
          </label>

          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_discrete"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs text-neutral-700 dark:text-neutral-300">Discrete Unit (Cannot be sold in partial quantities)</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveUOM">
            {{ editingId ? 'Update Unit' : 'Create Unit' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Delete Unit of Measure"
      :message="`Delete ${itemToDelete?.name} (${itemToDelete?.symbol})? Units used by products or documents cannot be deleted.`"
      confirm-text="Delete Unit"
      variant="danger"
      :loading="isDeleting"
      @confirm="executeDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const uoms = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const feedbackMsg = ref('')
const errorMsg = ref('')
const editingId = ref('')
const showDeleteDialog = ref(false)
const isDeleting = ref(false)
const itemToDelete = ref<any>(null)

const modalForm = reactive({
  category_name: 'Packaging',
  name: '',
  symbol: '',
  conversion_rate: 1.0,
  decimal_places: 0,
  is_base_unit: false,
  is_discrete: true,
})

async function fetchUOMs() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/uoms')
    if (res.success && res.data) {
      uoms.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

function openEditModal(u: any) {
  editingId.value = u.id
  errorMsg.value = ''
  modalForm.category_name = u.category_name
  modalForm.name = u.name
  modalForm.symbol = u.symbol
  modalForm.conversion_rate = u.conversion_rate
  modalForm.decimal_places = u.decimal_places
  modalForm.is_base_unit = u.is_base_unit
  modalForm.is_discrete = u.is_discrete
  isModalOpen.value = true
}

function confirmDelete(u: any) {
  itemToDelete.value = u
  feedbackMsg.value = ''
  errorMsg.value = ''
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true
  const res = await api.delete(`/settings/uoms/${itemToDelete.value.id}`)
  isDeleting.value = false
  showDeleteDialog.value = false
  if (res.success) {
    feedbackMsg.value = `Unit ${itemToDelete.value.name} deleted`
    await fetchUOMs()
  } else {
    // 409 UOM_IN_USE: show the server's reason.
    errorMsg.value = res.error?.message || 'Failed to delete unit'
  }
  itemToDelete.value = null
}

function openCreateModal() {
  editingId.value = ''
  errorMsg.value = ''
  modalForm.category_name = 'Packaging'
  modalForm.name = ''
  modalForm.symbol = ''
  modalForm.conversion_rate = 1.0
  modalForm.decimal_places = 0
  modalForm.is_base_unit = false
  modalForm.is_discrete = true
  isModalOpen.value = true
}

async function saveUOM() {
  if (!modalForm.name || !modalForm.symbol) return
  isSaving.value = true
  feedbackMsg.value = ''
  errorMsg.value = ''

  try {
    const payload = {
      category_name: modalForm.category_name,
      name: modalForm.name,
      symbol: modalForm.symbol,
      conversion_rate: modalForm.conversion_rate,
      decimal_places: modalForm.decimal_places,
      is_base_unit: modalForm.is_base_unit,
      is_discrete: modalForm.is_discrete,
    }
    const res = editingId.value
      ? await api.put(`/settings/uoms/${editingId.value}`, payload)
      : await api.post('/settings/uoms', payload)

    if (res.success) {
      feedbackMsg.value = editingId.value ? 'Unit of measure updated successfully' : 'Unit of measure created successfully'
      isModalOpen.value = false
      await fetchUOMs()
    } else {
      errorMsg.value = res.error?.message || 'Failed to save unit'
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchUOMs()
})
</script>
