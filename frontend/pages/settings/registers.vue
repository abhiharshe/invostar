<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          POS Terminals &amp; Hardware
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Configure cashier checkout registers, ESC/POS thermal receipt printers, and cash drawer settings
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        Add POS Terminal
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

    <!-- Registers Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Register Name</th>
              <th class="py-4 px-6 font-medium">Code</th>
              <th class="py-4 px-6 font-medium">Branch Outlet</th>
              <th class="py-4 px-6 font-medium">Warehouse Stock Source</th>
              <th class="py-4 px-6 font-medium">Printer Profile</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="7" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr v-else-if="registers.length === 0">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-computer-line text-3xl mb-2 block" />
                <span>No POS registers configured yet.</span>
              </td>
            </tr>
            <tr
              v-for="reg in registers"
              :key="reg.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <i class="ri-computer-line text-primary" />
                  <span>{{ reg.name }}</span>
                </div>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400 font-mono text-xs">
                {{ reg.code }}
              </td>
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                {{ reg.branch_name }}
              </td>
              <td class="py-4 px-6 text-neutral-500">
                {{ reg.warehouse_name }}
              </td>
              <td class="py-4 px-6">
                <span class="inline-flex items-center gap-1 text-[11px] font-mono text-neutral-600 dark:text-neutral-400 bg-neutral-100 dark:bg-neutral-800 px-2 py-0.5 rounded">
                  <i class="ri-printer-line" />
                  {{ reg.default_printer_config?.type || 'WebUSB' }} ({{ reg.default_printer_config?.paper_width || '80mm' }})
                </span>
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="reg.is_active ? 'success' : 'neutral'" size="sm" dot>
                  {{ reg.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-right space-x-2 whitespace-nowrap">
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors cursor-pointer"
                  title="Edit Register"
                  @click="openEditModal(reg)"
                >
                  <i class="ri-edit-line text-base" />
                </button>
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors cursor-pointer"
                  title="Deactivate POS Terminal"
                  @click="confirmDelete(reg)"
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
      :title="isEditing ? 'Edit POS Terminal' : 'Add New POS Terminal'"
      size="md"
    >
      <form @submit.prevent="saveRegister" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Terminal / Lane Name"
            required
            placeholder="e.g. Front Counter Lane 01"
            prefix-icon="ri-computer-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.code"
            label="Register Code"
            required
            :disabled="isEditing"
            placeholder="e.g. REG-02"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Assigned Branch Outlet <span class="text-red-500">*</span>
          </label>
          <select
            v-model="modalForm.branch_id"
            required
            :disabled="isEditing"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 border border-neutral-300 dark:border-neutral-700 rounded-md py-2 px-3 focus:outline-none focus:ring-2 focus:ring-primary"
          >
            <option value="" disabled>Select Branch</option>
            <option v-for="b in branches" :key="b.id" :value="b.id">
              {{ b.name }} ({{ b.code }})
            </option>
          </select>
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Warehouse Stock Source <span class="text-red-500">*</span>
          </label>
          <select
            v-model="modalForm.warehouse_id"
            required
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 border border-neutral-300 dark:border-neutral-700 rounded-md py-2 px-3 focus:outline-none focus:ring-2 focus:ring-primary"
          >
            <option value="" disabled>Select Warehouse</option>
            <option v-for="w in warehouses" :key="w.id" :value="w.id">
              {{ w.name }} ({{ w.code }})
            </option>
          </select>
        </div>

        <!-- ESC/POS Thermal Printer Profile -->
        <div class="p-3 bg-neutral-50 dark:bg-neutral-800/50 rounded-md border border-neutral-200 dark:border-neutral-800 space-y-3">
          <span class="text-xs font-semibold text-neutral-900 dark:text-white flex items-center gap-1">
            <i class="ri-printer-line text-primary" />
            ESC/POS Thermal Receipt Printer Profile
          </span>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="text-[11px] font-medium text-neutral-600 dark:text-neutral-400 block mb-1">Interface</label>
              <select
                v-model="modalForm.printer_type"
                class="w-full text-xs font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white border border-neutral-300 dark:border-neutral-700 rounded py-1.5 px-2"
              >
                <option value="webusb">WebUSB (Direct)</option>
                <option value="lan">Network LAN (IP)</option>
                <option value="browser">Browser Print Dialog</option>
              </select>
            </div>

            <div>
              <label class="text-[11px] font-medium text-neutral-600 dark:text-neutral-400 block mb-1">Paper Roll</label>
              <select
                v-model="modalForm.printer_paper"
                class="w-full text-xs font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white border border-neutral-300 dark:border-neutral-700 rounded py-1.5 px-2"
              >
                <option value="80mm">80mm Standard</option>
                <option value="58mm">58mm Compact</option>
              </select>
            </div>
          </div>

          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.auto_cut"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs text-neutral-700 dark:text-neutral-300">Trigger Auto-Cutter on receipt completion</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveRegister">
            {{ isEditing ? 'Save Changes' : 'Create Register' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>
    <!-- Confirm Deletion Dialog -->
    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Deactivate POS Terminal"
      :message="`Are you sure you want to deactivate ${itemToDelete?.name} (${itemToDelete?.code})? Open shifts should be closed first.`"
      confirm-text="Deactivate Terminal"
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
const registers = ref<any[]>([])
const branches = ref<any[]>([])
const warehouses = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const isEditing = ref(false)
const selectedRegId = ref('')
const feedbackMsg = ref('')

const showDeleteDialog = ref(false)
const itemToDelete = ref<any>(null)
const isDeleting = ref(false)

function confirmDelete(reg: any) {
  itemToDelete.value = reg
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true
  try {
    const res = await api.delete(`/settings/registers/${itemToDelete.value.id}`)
    if (res.success) {
      feedbackMsg.value = `Terminal ${itemToDelete.value.name} deactivated successfully`
      showDeleteDialog.value = false
      itemToDelete.value = null
      await fetchRegisters()
    }
  } catch (err: any) {
    console.error('Failed to deactivate register', err)
  } finally {
    isDeleting.value = false
  }
}

const modalForm = reactive({
  name: '',
  code: '',
  branch_id: '',
  warehouse_id: '',
  printer_type: 'webusb',
  printer_paper: '80mm',
  auto_cut: true,
  is_active: true,
})

async function fetchRegisters() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/registers')
    if (res.success && res.data) {
      registers.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

async function fetchMeta() {
  const [bRes, wRes] = await Promise.all([
    api.get<any[]>('/settings/branches'),
    api.get<any[]>('/settings/warehouses'),
  ])
  if (bRes.success && bRes.data) branches.value = bRes.data
  if (wRes.success && wRes.data) warehouses.value = wRes.data
}

function openCreateModal() {
  isEditing.value = false
  selectedRegId.value = ''
  modalForm.name = ''
  modalForm.code = ''
  modalForm.branch_id = branches.value[0]?.id || ''
  modalForm.warehouse_id = warehouses.value[0]?.id || ''
  modalForm.printer_type = 'webusb'
  modalForm.printer_paper = '80mm'
  modalForm.auto_cut = true
  modalForm.is_active = true
  isModalOpen.value = true
}

function openEditModal(reg: any) {
  isEditing.value = true
  selectedRegId.value = reg.id
  modalForm.name = reg.name
  modalForm.code = reg.code
  modalForm.branch_id = reg.branch_id
  modalForm.warehouse_id = reg.warehouse_id
  modalForm.printer_type = reg.default_printer_config?.type || 'webusb'
  modalForm.printer_paper = reg.default_printer_config?.paper_width || '80mm'
  modalForm.auto_cut = reg.default_printer_config?.auto_cut ?? true
  modalForm.is_active = reg.is_active
  isModalOpen.value = true
}

async function saveRegister() {
  if (!modalForm.name || !modalForm.branch_id || !modalForm.warehouse_id) return
  isSaving.value = true
  feedbackMsg.value = ''

  const printerConfig = {
    type: modalForm.printer_type,
    paper_width: modalForm.printer_paper,
    auto_cut: modalForm.auto_cut,
  }

  try {
    let res: any
    if (isEditing.value) {
      res = await api.put(`/settings/registers/${selectedRegId.value}`, {
        name: modalForm.name,
        warehouse_id: modalForm.warehouse_id,
        default_printer_config: printerConfig,
        is_active: modalForm.is_active,
      })
    } else {
      res = await api.post('/settings/registers', {
        name: modalForm.name,
        code: modalForm.code,
        branch_id: modalForm.branch_id,
        warehouse_id: modalForm.warehouse_id,
        default_printer_config: printerConfig,
      })
    }

    if (res.success) {
      feedbackMsg.value = isEditing.value ? 'Terminal updated successfully' : 'Terminal created successfully'
      isModalOpen.value = false
      await fetchRegisters()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchRegisters()
  fetchMeta()
})
</script>
