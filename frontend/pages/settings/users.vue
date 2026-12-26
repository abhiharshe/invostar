<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Staff &amp; User Accounts
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Manage employee roster, security roles, branch outlet permissions, and active login access
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-user-add-line"
        @click="openCreateUserModal"
      >
        Add Staff Member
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

    <!-- Users Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Staff Member</th>
              <th class="py-4 px-6 font-medium">Assigned Role</th>
              <th class="py-4 px-6 font-medium">Branch Scope</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium">Last Active</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="6" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr
              v-for="u in users"
              :key="u.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-3">
                  <div class="w-8 h-8 rounded-full bg-primary-surface dark:bg-primary/20 text-primary dark:text-primary-soft flex items-center justify-center font-medium text-xs">
                    {{ getUserInitials(u.full_name) }}
                  </div>
                  <div>
                    <p class="font-medium text-neutral-900 dark:text-white">{{ u.full_name }}</p>
                    <p class="text-[11px] text-neutral-400">{{ u.email }}</p>
                  </div>
                </div>
              </td>
              <td class="py-4 px-6">
                <div class="flex flex-wrap gap-1">
                  <BaseBadge
                    v-for="r in u.roles"
                    :key="r"
                    :variant="u.is_superadmin ? 'primary' : 'neutral'"
                    size="sm"
                  >
                    {{ r }}
                  </BaseBadge>
                  <BaseBadge v-if="u.is_superadmin" variant="primary" size="sm">SuperAdmin</BaseBadge>
                </div>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400">
                <span>{{ getBranchName(u.branch_id) }}</span>
              </td>
              <td class="py-4 px-6">
                <BaseBadge :variant="u.is_active ? 'success' : 'danger'" size="sm" dot>
                  {{ u.is_active ? 'Active' : 'Suspended' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-6 text-neutral-400 text-xs">
                {{ u.last_login_at ? new Date(u.last_login_at).toLocaleDateString() : 'Never' }}
              </td>
              <td class="py-4 px-6 text-right space-x-2">
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors cursor-pointer"
                  title="Edit User"
                  @click="openEditUserModal(u)"
                >
                  <i class="ri-edit-line text-base" />
                </button>
                <button
                  type="button"
                  class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors cursor-pointer"
                  title="Deactivate Staff Account"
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

    <!-- Create/Edit Drawer -->
    <BaseDrawer
      v-model="isModalOpen"
      :title="isEditing ? 'Edit Staff Member' : 'Invite New Staff Member'"
      size="md"
    >
      <form @submit.prevent="saveUser" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.full_name"
            label="Full Name"
            required
            placeholder="e.g. Rachel Adams"
            prefix-icon="ri-user-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.email"
            label="Email Address"
            type="email"
            required
            :disabled="isEditing"
            placeholder="rachel.adams@invostar.io"
            prefix-icon="ri-mail-line"
          />
        </div>

        <div v-if="!isEditing">
          <BaseInput
            v-model="modalForm.password"
            label="Temporary Initial Password"
            type="password"
            required
            placeholder="Minimum 8 characters"
            prefix-icon="ri-lock-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.phone"
            label="Phone Number (Optional)"
            placeholder="+1-555-0182"
            prefix-icon="ri-phone-line"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Assigned RBAC Role <span class="text-red-500">*</span>
          </label>
          <select
            v-model="modalForm.role_id"
            required
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 border border-neutral-300 dark:border-neutral-700 rounded-md py-2 px-3 focus:outline-none focus:ring-2 focus:ring-primary"
          >
            <option value="" disabled>Select Role</option>
            <option v-for="role in roles" :key="role.id" :value="role.id">
              {{ role.name }} ({{ role.is_system ? 'System' : 'Custom' }})
            </option>
          </select>
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Branch Access Scope
          </label>
          <select
            v-model="modalForm.branch_id"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 border border-neutral-300 dark:border-neutral-700 rounded-md py-2 px-3 focus:outline-none focus:ring-2 focus:ring-primary"
          >
            <option value="">Global (All Store Branches)</option>
            <option v-for="b in branches" :key="b.id" :value="b.id">
              {{ b.name }} ({{ b.code }})
            </option>
          </select>
        </div>

        <div v-if="isEditing" class="pt-2">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_active"
              type="checkbox"
              class="w-4 h-4 rounded text-primary focus:ring-primary"
            />
            <span class="text-xs font-medium text-neutral-700 dark:text-neutral-300">Staff account is active and permitted to login</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveUser">
            {{ isEditing ? 'Save Changes' : 'Create Staff User' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>
    <!-- Confirm Deletion Dialog -->
    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Deactivate Staff Member"
      :message="`Are you sure you want to deactivate ${itemToDelete?.full_name}? The user will immediately lose access to sign in.`"
      confirm-text="Deactivate User"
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
const users = ref<any[]>([])
const roles = ref<any[]>([])
const branches = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const isEditing = ref(false)
const selectedUserId = ref('')
const feedbackMsg = ref('')

const showDeleteDialog = ref(false)
const itemToDelete = ref<any>(null)
const isDeleting = ref(false)

function confirmDelete(u: any) {
  itemToDelete.value = u
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true
  try {
    const res = await api.delete(`/settings/users/${itemToDelete.value.id}`)
    if (res.success) {
      feedbackMsg.value = `Staff user ${itemToDelete.value.full_name} deactivated successfully`
      showDeleteDialog.value = false
      itemToDelete.value = null
      await fetchUsers()
    }
  } catch (err: any) {
    console.error('Failed to deactivate user', err)
  } finally {
    isDeleting.value = false
  }
}

const modalForm = reactive({
  full_name: '',
  email: '',
  password: '',
  phone: '',
  role_id: '',
  branch_id: '',
  is_active: true,
})

async function fetchUsers() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/users')
    if (res.success && res.data) {
      users.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

async function fetchMeta() {
  const [rRes, bRes] = await Promise.all([
    api.get<any[]>('/settings/roles'),
    api.get<any[]>('/settings/branches'),
  ])
  if (rRes.success && rRes.data) roles.value = rRes.data
  if (bRes.success && bRes.data) branches.value = bRes.data
}

function getUserInitials(name: string) {
  if (!name) return 'U'
  const parts = name.trim().split(' ')
  return parts.length >= 2 ? `${parts[0][0]}${parts[1][0]}`.toUpperCase() : name.slice(0, 2).toUpperCase()
}

function getBranchName(branchId: string) {
  if (!branchId) return 'Global (All Branches)'
  const b = branches.value.find((item) => item.id === branchId)
  return b ? b.name : 'Branch Restricted'
}

function openCreateUserModal() {
  isEditing.value = false
  selectedUserId.value = ''
  modalForm.full_name = ''
  modalForm.email = ''
  modalForm.password = ''
  modalForm.phone = ''
  modalForm.role_id = roles.value[0]?.id || ''
  modalForm.branch_id = ''
  modalForm.is_active = true
  isModalOpen.value = true
}

function openEditUserModal(u: any) {
  isEditing.value = true
  selectedUserId.value = u.id
  modalForm.full_name = u.full_name
  modalForm.email = u.email
  modalForm.phone = u.phone
  modalForm.role_id = u.role_ids?.[0] || roles.value[0]?.id || ''
  modalForm.branch_id = u.branch_id || ''
  modalForm.is_active = u.is_active
  isModalOpen.value = true
}

async function saveUser() {
  if (!modalForm.full_name || !modalForm.role_id || (!isEditing.value && (!modalForm.email || !modalForm.password))) return
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    let res: any
    if (isEditing.value) {
      res = await api.put(`/settings/users/${selectedUserId.value}`, {
        full_name: modalForm.full_name,
        phone: modalForm.phone,
        role_id: modalForm.role_id,
        branch_id: modalForm.branch_id || null,
        is_active: modalForm.is_active,
      })
    } else {
      res = await api.post('/settings/users', {
        full_name: modalForm.full_name,
        email: modalForm.email,
        password: modalForm.password,
        phone: modalForm.phone,
        role_id: modalForm.role_id,
        branch_id: modalForm.branch_id || null,
      })
    }

    if (res.success) {
      feedbackMsg.value = isEditing.value ? 'Staff user updated successfully' : 'Staff member created successfully'
      isModalOpen.value = false
      await fetchUsers()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchUsers()
  fetchMeta()
})
</script>
