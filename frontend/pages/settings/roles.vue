<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Dynamic RBAC Roles &amp; Permissions
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Configure runtime access control policies, custom job roles, and domain-level permission matrices
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-shield-keyhole-line"
        @click="openCreateRoleModal"
      >
        Create Custom Role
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

    <!-- Roles List Cards -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      <div
        v-for="role in roles"
        :key="role.id"
        class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-5 flex flex-col justify-between hover:border-[#766a7a] transition-colors shadow-xs"
      >
        <div>
          <div class="flex items-center justify-between mb-2">
            <h2 class="text-sm font-semibold text-neutral-900 dark:text-white">
              {{ role.name }}
            </h2>
            <BaseBadge :variant="role.is_system ? 'primary' : 'neutral'" size="sm">
              {{ role.is_system ? 'System Role' : 'Custom Role' }}
            </BaseBadge>
          </div>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 line-clamp-2 mb-4 leading-relaxed">
            {{ role.description || 'No description provided.' }}
          </p>
        </div>

        <div class="pt-4 border-t border-neutral-100 dark:border-neutral-800 flex items-center justify-between text-xs">
          <span class="text-neutral-500 flex items-center gap-1">
            <i class="ri-key-line text-[#766a7a]" />
            {{ role.permissions_count }} permissions
          </span>

          <div class="flex items-center gap-2">
            <button
              type="button"
              class="px-2 py-1 rounded text-xs font-medium text-[#766a7a] hover:bg-[#f3f0f5] dark:hover:bg-[#766a7a]/20 transition-colors cursor-pointer"
              @click="openEditRoleModal(role)"
            >
              Configure Matrix
            </button>
            <button
              v-if="!role.is_system"
              type="button"
              class="p-1 rounded text-red-500 hover:bg-red-50 dark:hover:bg-red-950/30 transition-colors cursor-pointer"
              title="Delete Role"
              @click="deleteRole(role)"
            >
              <i class="ri-delete-bin-line" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Interactive Dynamic RBAC Permission Matrix Modal Drawer -->
    <BaseModal
      v-model="isModalOpen"
      :title="isEditing ? `Edit Role: ${modalForm.name}` : 'Create Dynamic RBAC Role'"
      size="lg"
    >
      <div class="space-y-4 max-h-[70vh] overflow-y-auto pr-1">
        <!-- Role Meta -->
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <BaseInput
              v-model="modalForm.name"
              label="Role Title"
              required
              :disabled="selectedRole?.is_system"
              placeholder="e.g. Regional Inventory Auditor"
              prefix-icon="ri-shield-user-line"
            />
          </div>

          <div>
            <BaseInput
              v-model="modalForm.description"
              label="Description / Purpose"
              placeholder="Brief summary of job responsibilities"
              prefix-icon="ri-information-line"
            />
          </div>
        </div>

        <!-- Permission Matrix Section -->
        <div class="pt-2">
          <div class="flex items-center justify-between pb-2 mb-3 border-b border-neutral-200 dark:border-neutral-800">
            <div>
              <span class="text-xs font-semibold text-neutral-900 dark:text-white uppercase tracking-wider">
                Granular Permission Matrix
              </span>
              <p class="text-[11px] text-neutral-500">Select allowed &lt;domain&gt;:&lt;resource&gt;:&lt;action&gt; capabilities</p>
            </div>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="text-[11px] font-medium text-[#766a7a] hover:underline cursor-pointer"
                @click="selectAllPermissions"
              >
                Select All
              </button>
              <span class="text-neutral-300">&bull;</span>
              <button
                type="button"
                class="text-[11px] font-medium text-neutral-500 hover:underline cursor-pointer"
                @click="clearAllPermissions"
              >
                Clear All
              </button>
            </div>
          </div>

          <!-- Grouped by Domain Accordion / Card -->
          <div class="space-y-4">
            <div
              v-for="(domainPerms, domainName) in groupedPermissions"
              :key="domainName"
              class="border border-neutral-200 dark:border-neutral-800 rounded-md p-3 bg-neutral-50/50 dark:bg-neutral-800/20"
            >
              <div class="flex items-center justify-between pb-2 mb-2 border-b border-neutral-200/50 dark:border-neutral-800">
                <span class="text-xs font-semibold capitalize text-neutral-800 dark:text-neutral-200 flex items-center gap-1.5">
                  <i class="ri-folder-keyhole-line text-[#766a7a]" />
                  {{ domainName }} Domain ({{ domainPerms.length }})
                </span>
                <button
                  type="button"
                  class="text-[11px] text-[#766a7a] hover:underline cursor-pointer"
                  @click="toggleDomain(domainPerms)"
                >
                  Toggle Domain
                </button>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <label
                  v-for="p in domainPerms"
                  :key="p.code"
                  class="flex items-start gap-2 p-2 rounded bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800 cursor-pointer select-none hover:border-[#766a7a]/50"
                >
                  <input
                    type="checkbox"
                    :value="p.code"
                    v-model="modalForm.selectedPermissions"
                    class="mt-0.5 w-4 h-4 rounded text-[#766a7a] focus:ring-[#766a7a]"
                  />
                  <div class="min-w-0">
                    <p class="text-xs font-medium text-neutral-900 dark:text-neutral-100 truncate">
                      {{ p.name }}
                    </p>
                    <p class="text-[10px] text-neutral-400 font-mono truncate">
                      {{ p.code }}
                    </p>
                  </div>
                </label>
              </div>
            </div>
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <span class="text-xs text-neutral-500">
            Selected: <strong class="text-neutral-900 dark:text-white">{{ modalForm.selectedPermissions.length }}</strong> permissions
          </span>
          <div class="flex items-center gap-2">
            <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
              Cancel
            </BaseButton>
            <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveRole">
              {{ isEditing ? 'Save Role Changes' : 'Create Custom Role' }}
            </BaseButton>
          </div>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseModal from '~/components/common/BaseModal.vue'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const roles = ref<any[]>([])
const allPermissions = ref<any[]>([])
const isModalOpen = ref(false)
const isEditing = ref(false)
const isSaving = ref(false)
const selectedRole = ref<any>(null)
const feedbackMsg = ref('')

const modalForm = reactive({
  name: '',
  description: '',
  selectedPermissions: [] as string[],
})

const groupedPermissions = computed(() => {
  const map: Record<string, any[]> = {}
  for (const p of allPermissions.value) {
    if (!map[p.domain]) {
      map[p.domain] = []
    }
    map[p.domain].push(p)
  }
  return map
})

async function fetchRoles() {
  try {
    const res = await api.get<any[]>('/settings/roles')
    if (res.success && res.data) {
      roles.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  }
}

async function fetchPermissions() {
  try {
    const res = await api.get<any[]>('/settings/permissions')
    if (res.success && res.data) {
      allPermissions.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  }
}

function openCreateRoleModal() {
  isEditing.value = false
  selectedRole.value = null
  modalForm.name = ''
  modalForm.description = ''
  modalForm.selectedPermissions = []
  isModalOpen.value = true
}

function openEditRoleModal(role: any) {
  isEditing.value = true
  selectedRole.value = role
  modalForm.name = role.name
  modalForm.description = role.description
  modalForm.selectedPermissions = [...(role.permissions || [])]
  isModalOpen.value = true
}

function selectAllPermissions() {
  modalForm.selectedPermissions = allPermissions.value.map((p) => p.code)
}

function clearAllPermissions() {
  modalForm.selectedPermissions = []
}

function toggleDomain(perms: any[]) {
  const codes = perms.map((p) => p.code)
  const allSelected = codes.every((c) => modalForm.selectedPermissions.includes(c))
  if (allSelected) {
    modalForm.selectedPermissions = modalForm.selectedPermissions.filter((c) => !codes.includes(c))
  } else {
    for (const c of codes) {
      if (!modalForm.selectedPermissions.includes(c)) {
        modalForm.selectedPermissions.push(c)
      }
    }
  }
}

async function saveRole() {
  if (!modalForm.name) return
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    let res: any
    if (isEditing.value && selectedRole.value) {
      res = await api.put(`/settings/roles/${selectedRole.value.id}`, {
        name: modalForm.name,
        description: modalForm.description,
        permissions: modalForm.selectedPermissions,
      })
    } else {
      res = await api.post('/settings/roles', {
        name: modalForm.name,
        description: modalForm.description,
        permissions: modalForm.selectedPermissions,
      })
    }

    if (res.success) {
      feedbackMsg.value = isEditing.value ? 'Role updated successfully' : 'Custom role created successfully'
      isModalOpen.value = false
      await fetchRoles()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

async function deleteRole(role: any) {
  if (confirm(`Are you sure you want to delete role "${role.name}"?`)) {
    const res = await api.delete(`/settings/roles/${role.id}`)
    if (res.success) {
      feedbackMsg.value = 'Role deleted successfully'
      await fetchRoles()
    }
  }
}

onMounted(() => {
  fetchRoles()
  fetchPermissions()
})
</script>
