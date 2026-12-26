<template>
  <div class="space-y-6 max-w-4xl mx-auto">
    <!-- Page Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          User Profile &amp; Security
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Manage your account credentials, security preferences, and active terminal sessions
        </p>
      </div>

      <div class="flex items-center gap-2">
        <BaseBadge :variant="authStore.isSuperadmin ? 'primary' : 'neutral'" size="sm">
          {{ authStore.isSuperadmin ? 'Superadmin' : (authStore.roles[0] || 'Staff User') }}
        </BaseBadge>
      </div>
    </div>

    <!-- Feedback Alerts -->
    <div
      v-if="profileSuccess"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ profileSuccess }}</span>
    </div>

    <div
      v-if="profileError"
      class="p-4 rounded-md bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-900/50 flex items-center gap-2 text-xs text-red-800 dark:text-red-300"
    >
      <i class="ri-error-warning-line text-sm" />
      <span>{{ profileError }}</span>
    </div>

    <!-- 2-Column Grid -->
    <div class="grid grid-cols-1 md:grid-cols-3 gap-6">
      <!-- Left Column: User Summary Card -->
      <div class="md:col-span-1 space-y-4">
        <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 text-center">
          <div class="w-20 h-20 rounded-full bg-primary-surface dark:bg-primary/20 text-primary dark:text-primary-soft border-2 border-primary/30 mx-auto flex items-center justify-center text-2xl font-semibold mb-4">
            {{ userInitials }}
          </div>
          <h2 class="text-base font-semibold text-neutral-900 dark:text-white">
            {{ profileForm.fullName || 'Alex Vance' }}
          </h2>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 truncate">
            {{ profileForm.email || 'alex.vance@invostar.io' }}
          </p>

          <div class="mt-4 pt-4 border-t border-neutral-100 dark:border-neutral-800 space-y-2 text-left text-xs">
            <div class="flex items-center justify-between text-neutral-500">
              <span>Organization:</span>
              <span class="font-medium text-neutral-800 dark:text-neutral-200">{{ authStore.organizationName }}</span>
            </div>
            <div class="flex items-center justify-between text-neutral-500">
              <span>Active Branch:</span>
              <span class="font-medium text-neutral-800 dark:text-neutral-200">{{ authStore.branchName }}</span>
            </div>
            <div class="flex items-center justify-between text-neutral-500">
              <span>Authentication:</span>
              <span class="text-emerald-600 dark:text-emerald-400 font-medium flex items-center gap-1">
                <i class="ri-shield-check-line" /> Argon2id
              </span>
            </div>
          </div>
        </div>

        <!-- Security Advisory Card -->
        <div class="bg-neutral-50 dark:bg-neutral-900/50 border border-neutral-200 dark:border-neutral-800 rounded-lg p-4 text-xs text-neutral-600 dark:text-neutral-400 space-y-2">
          <div class="flex items-center gap-2 font-medium text-neutral-900 dark:text-neutral-100">
            <i class="ri-lock-password-line text-primary" />
            <span>Single-Device Protection</span>
          </div>
          <p class="leading-relaxed">
            Logging in on a new browser terminal automatically invalidates previous session tokens to protect financial operations.
          </p>
        </div>
      </div>

      <!-- Right Column: Settings Tabs (General Profile & Change Password) -->
      <div class="md:col-span-2 space-y-6">
        <!-- Section 1: Personal Profile Information -->
        <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6">
          <h3 class="text-sm font-semibold text-neutral-900 dark:text-white mb-1">
            General Information
          </h3>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 mb-4">
            Update your public staff identity and contact email
          </p>

          <form @submit.prevent="handleUpdateProfile" class="space-y-4">
            <div>
              <BaseInput
                v-model="profileForm.fullName"
                label="Full Name"
                required
                placeholder="e.g. Alex Vance"
                prefix-icon="ri-user-line"
              />
            </div>

            <div>
              <BaseInput
                v-model="profileForm.email"
                label="Email Address"
                type="email"
                required
                placeholder="alex.vance@invostar.io"
                prefix-icon="ri-mail-line"
              />
            </div>

            <div class="pt-2 flex justify-end">
              <BaseButton
                type="submit"
                variant="primary"
                :loading="isUpdatingProfile"
                icon="ri-save-line"
              >
                Save Profile Changes
              </BaseButton>
            </div>
          </form>
        </div>

        <!-- Section 2: Change Password -->
        <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6">
          <h3 class="text-sm font-semibold text-neutral-900 dark:text-white mb-1">
            Change Password
          </h3>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 mb-4">
            Ensure your new password contains at least 8 characters
          </p>

          <form @submit.prevent="handleChangePassword" class="space-y-4">
            <div>
              <BaseInput
                v-model="passwordForm.currentPassword"
                label="Current Password"
                type="password"
                required
                placeholder="••••••••"
                prefix-icon="ri-lock-unlock-line"
              />
            </div>

            <div>
              <BaseInput
                v-model="passwordForm.newPassword"
                label="New Password"
                type="password"
                required
                placeholder="Minimum 8 characters"
                prefix-icon="ri-lock-line"
              />
            </div>

            <div>
              <BaseInput
                v-model="passwordForm.confirmPassword"
                label="Confirm New Password"
                type="password"
                required
                placeholder="Re-enter new password"
                prefix-icon="ri-lock-check-line"
                :error="passwordMismatchError"
              />
            </div>

            <div class="pt-2 flex justify-end">
              <BaseButton
                type="submit"
                variant="primary"
                :loading="isChangingPassword"
                icon="ri-shield-keyhole-line"
              >
                Update Password
              </BaseButton>
            </div>
          </form>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useAuthStore } from '~/stores/auth'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'

const authStore = useAuthStore()
const api = useApi()

const profileForm = reactive({
  fullName: '',
  email: '',
})

const passwordForm = reactive({
  currentPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const isUpdatingProfile = ref(false)
const isChangingPassword = ref(false)
const profileSuccess = ref('')
const profileError = ref('')
const passwordMismatchError = ref('')

onMounted(() => {
  if (authStore.user) {
    profileForm.fullName = authStore.user.full_name || ''
    profileForm.email = authStore.user.email || ''
  } else {
    profileForm.fullName = 'Alex Vance'
    profileForm.email = 'alex.vance@invostar.io'
  }
})

const userInitials = computed(() => {
  const name = profileForm.fullName || 'Alex Vance'
  const parts = name.trim().split(' ')
  if (parts.length >= 2) {
    return `${parts[0][0]}${parts[1][0]}`.toUpperCase()
  }
  return name.slice(0, 2).toUpperCase()
})

async function handleUpdateProfile() {
  profileSuccess.value = ''
  profileError.value = ''

  if (!profileForm.fullName || !profileForm.email) {
    profileError.value = 'Full name and email are required'
    return
  }

  isUpdatingProfile.value = true
  try {
    const res = await api.put('/auth/profile', {
      full_name: profileForm.fullName,
      email: profileForm.email,
    })

    if (res.success) {
      authStore.updateUser({
        full_name: profileForm.fullName,
        email: profileForm.email,
      })
      profileSuccess.value = 'Profile updated successfully'
    } else {
      profileError.value = res.error?.message || 'Failed to update profile'
    }
  } catch (err: any) {
    profileError.value = err.message || 'Error updating profile'
  } finally {
    isUpdatingProfile.value = false
  }
}

async function handleChangePassword() {
  profileSuccess.value = ''
  profileError.value = ''
  passwordMismatchError.value = ''

  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    passwordMismatchError.value = 'New passwords do not match'
    return
  }

  if (passwordForm.newPassword.length < 8) {
    profileError.value = 'New password must be at least 8 characters long'
    return
  }

  isChangingPassword.value = true
  try {
    const res = await api.post('/auth/change-password', {
      current_password: passwordForm.currentPassword,
      new_password: passwordForm.newPassword,
    })

    if (res.success) {
      profileSuccess.value = 'Password changed successfully'
      passwordForm.currentPassword = ''
      passwordForm.newPassword = ''
      passwordForm.confirmPassword = ''
    } else {
      profileError.value = res.error?.message || 'Failed to change password. Please verify your current password.'
    }
  } catch (err: any) {
    profileError.value = err.message || 'Error updating password'
  } finally {
    isChangingPassword.value = false
  }
}
</script>
