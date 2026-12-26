<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Branches &amp; Store Outlets
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Manage commercial sales locations, retail store counters, and regional branch outlets
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        Add New Branch
      </BaseButton>
    </div>

    <!-- Feedback Alerts -->
    <div
      v-if="feedbackMsg"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ feedbackMsg }}</span>
    </div>

    <!-- Branches Data Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Branch Name</th>
              <th class="py-4 px-6 font-medium">Code</th>
              <th class="py-4 px-6 font-medium">Contact</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="5" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr v-else-if="branches.length === 0">
              <td colspan="5" class="py-8 text-center text-neutral-400">
                <i class="ri-store-2-line text-3xl mb-2 block" />
                <span>No branches configured yet.</span>
              </td>
            </tr>
            <tr
              v-for="branch in branches"
              :key="branch.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <i class="ri-store-2-line text-primary" />
                  <span>{{ branch.name }}</span>
                  <BaseBadge v-if="branch.is_primary" variant="neutral" size="sm">Main</BaseBadge>
                </div>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400 font-mono text-xs">
                {{ branch.code }}
              </td>
              <td class="py-4 px-6 text-neutral-500">
                <span>{{ branch.phone || branch.email || '—' }}</span>
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="branch.is_active ? 'success' : 'neutral'" size="sm" dot>
                  {{ branch.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-right space-x-2">
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors cursor-pointer"
                  title="Edit Branch"
                  @click="openEditModal(branch)"
                >
                  <i class="ri-edit-line text-base" />
                </button>
                <button
                  v-if="!branch.is_primary"
                  type="button"
                  class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors cursor-pointer"
                  title="Deactivate Branch"
                  @click="confirmDelete(branch)"
                >
                  <i class="ri-delete-bin-line text-base" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Create/Edit Drawer -->
    <BaseDrawer
      v-model="isModalOpen"
      :title="isEditing ? 'Edit Store Branch' : 'Add New Store Branch'"
      size="md"
    >
      <form @submit.prevent="saveBranch" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Branch / Store Name"
            required
            placeholder="e.g. Uptown Retail Outlet"
            prefix-icon="ri-store-2-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.code"
            label="Unique Branch Code"
            required
            :disabled="isEditing"
            placeholder="e.g. STORE-02"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.phone"
            label="Phone Number"
            placeholder="+1-555-0199"
            prefix-icon="ri-phone-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.email"
            label="Contact Email"
            type="email"
            placeholder="branch02@invostar.io"
            prefix-icon="ri-mail-line"
          />
        </div>

        <div v-if="isEditing && !isPrimary" class="pt-2">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_active"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs font-medium text-neutral-700 dark:text-neutral-300">Branch is active and open for transactions</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveBranch">
            {{ isEditing ? 'Save Changes' : 'Create Branch' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>
    <!-- Confirm Deletion Dialog -->
    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Deactivate Store Branch"
      :message="`Are you sure you want to deactivate ${itemToDelete?.name} (${itemToDelete?.code})? Existing transactions and audit history will remain intact.`"
      confirm-text="Deactivate Branch"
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
const branches = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const isEditing = ref(false)
const selectedBranchId = ref('')
const feedbackMsg = ref('')
const isPrimary = ref(false)

const showDeleteDialog = ref(false)
const itemToDelete = ref<any>(null)
const isDeleting = ref(false)

function confirmDelete(branch: any) {
  itemToDelete.value = branch
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true
  try {
    const res = await api.delete(`/settings/branches/${itemToDelete.value.id}`)
    if (res.success) {
      feedbackMsg.value = `Branch ${itemToDelete.value.name} deactivated successfully`
      showDeleteDialog.value = false
      itemToDelete.value = null
      await fetchBranches()
    }
  } catch (err: any) {
    console.error('Failed to deactivate branch', err)
  } finally {
    isDeleting.value = false
  }
}

const modalForm = reactive({
  name: '',
  code: '',
  phone: '',
  email: '',
  is_active: true,
})

async function fetchBranches() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/branches')
    if (res.success && res.data) {
      branches.value = res.data
    }
  } catch (err: any) {
    console.error('Failed to load branches', err)
  } finally {
    isLoading.value = false
  }
}

function openCreateModal() {
  isEditing.value = false
  isPrimary.value = false
  selectedBranchId.value = ''
  modalForm.name = ''
  modalForm.code = ''
  modalForm.phone = ''
  modalForm.email = ''
  modalForm.is_active = true
  isModalOpen.value = true
}

function openEditModal(branch: any) {
  isEditing.value = true
  isPrimary.value = Boolean(branch.is_primary)
  selectedBranchId.value = branch.id
  modalForm.name = branch.name
  modalForm.code = branch.code
  modalForm.phone = branch.phone
  modalForm.email = branch.email
  modalForm.is_active = branch.is_active
  isModalOpen.value = true
}

async function saveBranch() {
  if (!modalForm.name || (!isEditing.value && !modalForm.code)) return
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    let res: any
    if (isEditing.value) {
      res = await api.put(`/settings/branches/${selectedBranchId.value}`, {
        name: modalForm.name,
        phone: modalForm.phone,
        email: modalForm.email,
        is_active: modalForm.is_active,
      })
    } else {
      res = await api.post('/settings/branches', {
        name: modalForm.name,
        code: modalForm.code,
        phone: modalForm.phone,
        email: modalForm.email,
      })
    }

    if (res.success) {
      feedbackMsg.value = isEditing.value ? 'Branch updated successfully' : 'Branch created successfully'
      isModalOpen.value = false
      await fetchBranches()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchBranches()
})
</script>
