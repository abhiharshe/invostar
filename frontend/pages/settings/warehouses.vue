<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Warehouses &amp; Storage Locations
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Manage central distribution centers, fulfillment stockrooms, and regional transit hubs
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        Add Warehouse
      </BaseButton>
    </div>

    <!-- Feedback Message -->
    <div
      v-if="feedbackMsg"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ feedbackMsg }}</span>
    </div>

    <!-- Warehouses Data Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Warehouse Name</th>
              <th class="py-4 px-6 font-medium">Code</th>
              <th class="py-4 px-6 font-medium">Linked Branch</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="5" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr v-else-if="warehouses.length === 0">
              <td colspan="5" class="py-8 text-center text-neutral-400">
                <i class="ri-archive-line text-3xl mb-2 block" />
                <span>No warehouses configured yet.</span>
              </td>
            </tr>
            <tr
              v-for="wh in warehouses"
              :key="wh.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <i class="ri-archive-line text-primary" />
                  <span>{{ wh.name }}</span>
                  <BaseBadge v-if="wh.is_primary" variant="neutral" size="sm">Main</BaseBadge>
                </div>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400 font-mono text-xs">
                {{ wh.code }}
              </td>
              <td class="py-4 px-6 text-neutral-500">
                <span>{{ wh.branch_name || 'Central / Unassigned' }}</span>
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="wh.is_active ? 'success' : 'neutral'" size="sm" dot>
                  {{ wh.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-right space-x-2">
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors cursor-pointer"
                  title="Edit Warehouse"
                  @click="openEditModal(wh)"
                >
                  <i class="ri-edit-line text-base" />
                </button>
                <button
                  v-if="!wh.is_primary"
                  type="button"
                  class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors cursor-pointer"
                  title="Deactivate Warehouse"
                  @click="confirmDelete(wh)"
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
      :title="isEditing ? 'Edit Warehouse' : 'Add New Warehouse'"
      size="md"
    >
      <form @submit.prevent="saveWarehouse" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Warehouse / Facility Name"
            required
            placeholder="e.g. Central Distribution Hub"
            prefix-icon="ri-archive-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.code"
            label="Warehouse Code"
            required
            :disabled="isEditing"
            placeholder="e.g. WH-02"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Linked Retail Branch (Optional)
          </label>
          <select
            v-model="modalForm.branch_id"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 border border-neutral-300 dark:border-neutral-700 rounded-md py-2 px-3 focus:outline-none focus:ring-2 focus:ring-primary"
          >
            <option value="">Unassigned / Central Hub</option>
            <option v-for="b in branches" :key="b.id" :value="b.id">
              {{ b.name }} ({{ b.code }})
            </option>
          </select>
        </div>

        <div v-if="isEditing && !isPrimary" class="pt-2">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_active"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs font-medium text-neutral-700 dark:text-neutral-300">Warehouse is active</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveWarehouse">
            {{ isEditing ? 'Save Changes' : 'Create Warehouse' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>
    <!-- Confirm Deletion Dialog -->
    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Deactivate Warehouse"
      :message="`Are you sure you want to deactivate ${itemToDelete?.name} (${itemToDelete?.code})? Stock records will be retained.`"
      confirm-text="Deactivate Warehouse"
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
const warehouses = ref<any[]>([])
const branches = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const isEditing = ref(false)
const selectedWhId = ref('')
const feedbackMsg = ref('')
const isPrimary = ref(false)

const showDeleteDialog = ref(false)
const itemToDelete = ref<any>(null)
const isDeleting = ref(false)

function confirmDelete(wh: any) {
  itemToDelete.value = wh
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true
  try {
    const res = await api.delete(`/settings/warehouses/${itemToDelete.value.id}`)
    if (res.success) {
      feedbackMsg.value = `Warehouse ${itemToDelete.value.name} deactivated successfully`
      showDeleteDialog.value = false
      itemToDelete.value = null
      await fetchWarehouses()
    }
  } catch (err: any) {
    console.error('Failed to deactivate warehouse', err)
  } finally {
    isDeleting.value = false
  }
}

const modalForm = reactive({
  name: '',
  code: '',
  branch_id: '',
  is_active: true,
})

async function fetchWarehouses() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/warehouses')
    if (res.success && res.data) {
      warehouses.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

async function fetchBranches() {
  try {
    const res = await api.get<any[]>('/settings/branches')
    if (res.success && res.data) {
      branches.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  }
}

function openCreateModal() {
  isEditing.value = false
  isPrimary.value = false
  selectedWhId.value = ''
  modalForm.name = ''
  modalForm.code = ''
  modalForm.branch_id = ''
  modalForm.is_active = true
  isModalOpen.value = true
}

function openEditModal(wh: any) {
  isEditing.value = true
  isPrimary.value = Boolean(wh.is_primary)
  selectedWhId.value = wh.id
  modalForm.name = wh.name
  modalForm.code = wh.code
  modalForm.branch_id = wh.branch_id || ''
  modalForm.is_active = wh.is_active
  isModalOpen.value = true
}

async function saveWarehouse() {
  if (!modalForm.name || (!isEditing.value && !modalForm.code)) return
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    let res: any
    if (isEditing.value) {
      res = await api.put(`/settings/warehouses/${selectedWhId.value}`, {
        name: modalForm.name,
        branch_id: modalForm.branch_id || null,
        is_active: modalForm.is_active,
      })
    } else {
      res = await api.post('/settings/warehouses', {
        name: modalForm.name,
        code: modalForm.code,
        branch_id: modalForm.branch_id || null,
      })
    }

    if (res.success) {
      feedbackMsg.value = isEditing.value ? 'Warehouse updated successfully' : 'Warehouse created successfully'
      isModalOpen.value = false
      await fetchWarehouses()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchWarehouses()
  fetchBranches()
})
</script>
