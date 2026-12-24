<template>
  <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg shadow-sm p-6 sm:p-8">
    <!-- Header -->
    <div class="mb-6 text-center">
      <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
        Welcome to Invostar
      </h1>
      <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
        Sign in to your enterprise terminal or cashier account
      </p>
    </div>

    <!-- Error Alert Banner -->
    <div
      v-if="errorMessage"
      class="mb-4 p-4 rounded-md bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-900/50 flex items-start gap-2 text-xs text-red-700 dark:text-red-400"
    >
      <i class="ri-error-warning-line text-sm shrink-0 mt-0.5" />
      <div class="flex-1">
        <span>{{ errorMessage }}</span>
      </div>
    </div>

    <!-- Success Notice (e.g. redirected after password reset) -->
    <div
      v-if="successMessage"
      class="mb-4 p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-start gap-2 text-xs text-emerald-700 dark:text-emerald-400"
    >
      <i class="ri-checkbox-circle-line text-sm shrink-0 mt-0.5" />
      <div class="flex-1">
        <span>{{ successMessage }}</span>
      </div>
    </div>

    <!-- Mode Toggle: Standard Email vs Quick Cashier PIN -->
    <div class="flex p-1 mb-6 bg-neutral-100 dark:bg-neutral-800 rounded-md">
      <button
        type="button"
        class="flex-1 py-1.5 text-xs font-medium rounded transition-all cursor-pointer"
        :class="
          !isCashierPinMode
            ? 'bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white shadow-xs'
            : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200'
        "
        @click="isCashierPinMode = false"
      >
        <i class="ri-mail-line mr-1 text-xs" />
        Staff Email
      </button>
      <button
        type="button"
        class="flex-1 py-1.5 text-xs font-medium rounded transition-all cursor-pointer"
        :class="
          isCashierPinMode
            ? 'bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white shadow-xs'
            : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200'
        "
        @click="isCashierPinMode = true"
      >
        <i class="ri-keypad-line mr-1 text-xs" />
        Cashier PIN
      </button>
    </div>

    <!-- Form: Standard Email Login -->
    <form v-if="!isCashierPinMode" @submit.prevent="handleLogin" class="space-y-4">
      <div>
        <BaseInput
          v-model="form.organizationCode"
          label="Organization Code (Optional)"
          placeholder="e.g. INVOSTAR-CORP"
          prefix-icon="ri-building-line"
        />
      </div>

      <div>
        <BaseInput
          v-model="form.email"
          label="Email Address"
          type="email"
          required
          placeholder="admin@invostar.io"
          prefix-icon="ri-mail-line"
          :error="fieldErrors.email"
        />
      </div>

      <div>
        <div class="flex items-center justify-between mb-1">
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300">
            Password <span class="text-red-500">*</span>
          </label>
          <NuxtLink
            to="/forgot-password"
            class="text-xs font-normal text-[#766a7a] hover:text-[#5f5462] dark:text-[#a094a4] transition-colors"
          >
            Forgot password?
          </NuxtLink>
        </div>
        <div class="relative flex items-center">
          <div class="absolute left-4 flex items-center pointer-events-none text-neutral-400">
            <i class="ri-lock-line" />
          </div>
          <input
            v-model="form.password"
            :type="showPassword ? 'text' : 'password'"
            required
            placeholder="••••••••"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 placeholder:text-neutral-400 border rounded-md py-2 pl-8 pr-10 transition-colors focus:outline-none focus:ring-2 focus:ring-[#766a7a] border-neutral-300 dark:border-neutral-700 focus:border-[#766a7a]"
            :class="fieldErrors.password ? 'border-red-500' : ''"
          />
          <button
            type="button"
            class="absolute right-3 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-300 cursor-pointer"
            @click="showPassword = !showPassword"
          >
            <i :class="showPassword ? 'ri-eye-off-line' : 'ri-eye-line'" />
          </button>
        </div>
        <p v-if="fieldErrors.password" class="text-xs text-red-500 mt-1">
          {{ fieldErrors.password }}
        </p>
      </div>

      <div class="flex items-center justify-between pt-2">
        <label class="flex items-center gap-2 cursor-pointer select-none">
          <input
            v-model="form.rememberMe"
            type="checkbox"
            class="w-4 h-4 rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a] cursor-pointer"
          />
          <span class="text-xs text-neutral-600 dark:text-neutral-400">Remember this device</span>
        </label>
      </div>

      <div class="pt-2">
        <BaseButton
          type="submit"
          variant="primary"
          class="w-full"
          :loading="isLoading"
          icon="ri-login-box-line"
        >
          Sign In
        </BaseButton>
      </div>
    </form>

    <!-- Form: Cashier PIN Mode -->
    <form v-else @submit.prevent="handlePinLogin" class="space-y-4">
      <div>
        <BaseInput
          v-model="cashierPinForm.cashierId"
          label="Cashier Badge / Staff ID"
          required
          placeholder="e.g. CSH-001"
          prefix-icon="ri-user-star-line"
        />
      </div>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
          Cashier 4-6 Digit Security PIN <span class="text-red-500">*</span>
        </label>
        <div class="relative flex items-center">
          <div class="absolute left-4 flex items-center pointer-events-none text-neutral-400">
            <i class="ri-key-line" />
          </div>
          <input
            v-model="cashierPinForm.pin"
            type="password"
            inputmode="numeric"
            maxlength="6"
            required
            placeholder="••••"
            class="w-full text-center tracking-widest text-lg font-medium bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white placeholder:text-neutral-400 border rounded-md py-2 border-neutral-300 dark:border-neutral-700 focus:outline-none focus:ring-2 focus:ring-[#766a7a]"
          />
        </div>
      </div>

      <div class="pt-2">
        <BaseButton
          type="submit"
          variant="primary"
          class="w-full"
          :loading="isLoading"
          icon="ri-arrow-right-line"
        >
          Open POS Terminal
        </BaseButton>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue'
import { useAuthStore } from '~/stores/auth'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'

definePageMeta({
  layout: 'auth',
})

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const api = useApi()

const isCashierPinMode = ref(false)
const showPassword = ref(false)
const isLoading = ref(false)
const errorMessage = ref('')
const successMessage = ref(route.query.reset === 'success' ? 'Password successfully updated. Please sign in.' : '')

const form = reactive({
  organizationCode: '',
  email: '',
  password: '',
  rememberMe: false,
})

const cashierPinForm = reactive({
  cashierId: '',
  pin: '',
})

const fieldErrors = reactive({
  email: '',
  password: '',
})

async function handleLogin() {
  errorMessage.value = ''
  fieldErrors.email = ''
  fieldErrors.password = ''

  if (!form.email) {
    fieldErrors.email = 'Email address is required'
    return
  }
  if (!form.password) {
    fieldErrors.password = 'Password is required'
    return
  }

  isLoading.value = true
  try {
    const res = await api.post<any>('/auth/login', {
      email: form.email,
      password: form.password,
      organization_code: form.organizationCode || undefined,
    })

    if (res.success && res.data) {
      authStore.setAuth(
        {
          id: res.data.user.id,
          organization_id: res.data.user.organization_id,
          branch_id: res.data.user.branch_id,
          email: res.data.user.email,
          full_name: res.data.user.full_name,
          is_superadmin: res.data.user.is_superadmin || false,
          roles: res.data.user.roles || [],
          permissions: res.data.user.permissions || [],
        },
        {
          access_token: res.data.tokens.access_token,
          refresh_token: res.data.tokens.refresh_token,
          expires_at: res.data.tokens.expires_at || '',
        },
        res.data.organization?.name
      )

      const resolvedBranchId = res.data.branch?.id || res.data.user.branch_id
      if (resolvedBranchId) {
        authStore.setActiveBranch({
          id: resolvedBranchId,
          name: res.data.branch?.name || 'Assigned Branch',
          code: res.data.branch?.code || 'BR-01',
          is_active: true,
        })
      }

      await authStore.hydrateSession(true)

      const redirect = (route.query.redirect as string) || '/'
      await navigateTo(redirect)
    } else {
      errorMessage.value = res.error?.message || 'Login failed. Please verify your credentials.'
    }
  } catch (err: any) {
    errorMessage.value = err.message || 'An unexpected error occurred.'
  } finally {
    isLoading.value = false
  }
}

async function handlePinLogin() {
  errorMessage.value = ''
  if (!cashierPinForm.cashierId || !cashierPinForm.pin) {
    errorMessage.value = 'Please enter both Cashier Badge ID and Security PIN'
    return
  }

  isLoading.value = true
  try {
    // Attempt standard login or POS PIN verification
    const res = await api.post<any>('/auth/login', {
      email: `${cashierPinForm.cashierId.toLowerCase()}@terminal.invostar.io`,
      password: cashierPinForm.pin,
    })

    if (res.success && res.data) {
      authStore.setAuth(
        res.data.user,
        res.data.tokens,
        res.data.organization?.name
      )
      const resolvedBranchId = res.data.branch?.id || res.data.user?.branch_id
      if (resolvedBranchId) {
        authStore.setActiveBranch({
          id: resolvedBranchId,
          name: res.data.branch?.name || 'Assigned Branch',
          code: res.data.branch?.code || 'BR-01',
          is_active: true,
        })
      }
      await authStore.hydrateSession(true)
      await navigateTo('/pos')
    } else {
      errorMessage.value = res.error?.message || 'Invalid cashier badge or PIN.'
    }
  } catch (err: any) {
    errorMessage.value = err.message || 'Error authenticating cashier.'
  } finally {
    isLoading.value = false
  }
}
</script>
