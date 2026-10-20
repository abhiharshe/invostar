<template>
  <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg shadow-sm p-6 sm:p-8">
    <!-- Header -->
    <div class="mb-6 text-center">
      <div class="w-12 h-12 rounded-full bg-[#f3f0f5] dark:bg-[#766a7a]/20 text-[#766a7a] dark:text-[#a094a4] mx-auto flex items-center justify-center mb-4">
        <i class="ri-shield-keyhole-line text-2xl" />
      </div>
      <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
        Set New Password
      </h1>
      <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
        Create a secure password complying with NIST SP 800-63B standards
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

    <!-- Form -->
    <form @submit.prevent="handleReset" class="space-y-4">
      <div>
        <BaseInput
          v-model="token"
          label="Verification Reset Token"
          required
          placeholder="Paste 64-character token"
          prefix-icon="ri-hashtag"
          :error="fieldErrors.token"
        />
      </div>

      <!-- New Password with Strength Meter -->
      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
          New Password <span class="text-red-500">*</span>
        </label>
        <div class="relative flex items-center">
          <div class="absolute left-4 flex items-center pointer-events-none text-neutral-400">
            <i class="ri-lock-line" />
          </div>
          <input
            v-model="newPassword"
            :type="showPassword ? 'text' : 'password'"
            required
            placeholder="Minimum 8 characters"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 placeholder:text-neutral-400 border rounded-md py-2 pl-8 pr-10 transition-colors focus:outline-none focus:ring-2 focus:ring-[#766a7a] border-neutral-300 dark:border-neutral-700 focus:border-[#766a7a]"
            :class="fieldErrors.newPassword ? 'border-red-500' : ''"
          />
          <button
            type="button"
            class="absolute right-3 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-300 cursor-pointer"
            @click="showPassword = !showPassword"
          >
            <i :class="showPassword ? 'ri-eye-off-line' : 'ri-eye-line'" />
          </button>
        </div>
        <p v-if="fieldErrors.newPassword" class="text-xs text-red-500 mt-1">
          {{ fieldErrors.newPassword }}
        </p>

        <!-- Password Strength Meter Bar -->
        <div v-if="newPassword" class="mt-2 space-y-1">
          <div class="h-1.5 w-full bg-neutral-200 dark:bg-neutral-800 rounded-full overflow-hidden flex gap-0.5">
            <div
              class="h-full transition-all duration-300 rounded-full"
              :class="strengthColor"
              :style="{ width: `${strengthPercent}%` }"
            />
          </div>
          <div class="flex items-center justify-between text-[11px] text-neutral-500 dark:text-neutral-400">
            <span>Strength: <strong :class="strengthTextColor">{{ strengthLabel }}</strong></span>
            <span>Min 8 characters</span>
          </div>
        </div>
      </div>

      <!-- Confirm New Password -->
      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
          Confirm New Password <span class="text-red-500">*</span>
        </label>
        <div class="relative flex items-center">
          <div class="absolute left-4 flex items-center pointer-events-none text-neutral-400">
            <i class="ri-lock-check-line" />
          </div>
          <input
            v-model="confirmPassword"
            :type="showPassword ? 'text' : 'password'"
            required
            placeholder="Re-enter new password"
            class="w-full text-sm font-normal bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 placeholder:text-neutral-400 border rounded-md py-2 pl-8 pr-10 transition-colors focus:outline-none focus:ring-2 focus:ring-[#766a7a] border-neutral-300 dark:border-neutral-700 focus:border-[#766a7a]"
            :class="fieldErrors.confirmPassword ? 'border-red-500' : ''"
          />
        </div>
        <p v-if="fieldErrors.confirmPassword" class="text-xs text-red-500 mt-1">
          {{ fieldErrors.confirmPassword }}
        </p>
      </div>

      <div class="pt-2">
        <BaseButton
          type="submit"
          variant="primary"
          class="w-full"
          :loading="isLoading"
          icon="ri-check-line"
        >
          Update Password
        </BaseButton>
      </div>

      <div class="text-center pt-2">
        <NuxtLink
          to="/login"
          class="text-xs font-normal text-neutral-500 hover:text-neutral-900 dark:hover:text-neutral-200 transition-colors inline-flex items-center gap-1"
        >
          <i class="ri-arrow-left-line" />
          Cancel and Return to Sign In
        </NuxtLink>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'

definePageMeta({
  layout: 'auth',
})

const route = useRoute()
const router = useRouter()
const api = useApi()

const token = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const showPassword = ref(false)
const isLoading = ref(false)
const errorMessage = ref('')

const fieldErrors = reactive({
  token: '',
  newPassword: '',
  confirmPassword: '',
})

onMounted(() => {
  if (route.query.token && typeof route.query.token === 'string') {
    token.value = route.query.token
  }
})

// Password Strength Evaluation
const strengthScore = computed(() => {
  const pwd = newPassword.value
  if (!pwd) return 0
  let score = 0
  if (pwd.length >= 8) score += 1
  if (pwd.length >= 12) score += 1
  if (/[A-Z]/.test(pwd) && /[a-z]/.test(pwd)) score += 1
  if (/[0-9]/.test(pwd)) score += 1
  if (/[^A-Za-z0-9]/.test(pwd)) score += 1
  return score
})

const strengthPercent = computed(() => (strengthScore.value / 5) * 100)

const strengthLabel = computed(() => {
  if (strengthScore.value <= 1) return 'Weak'
  if (strengthScore.value <= 3) return 'Moderate'
  if (strengthScore.value === 4) return 'Strong'
  return 'Very Strong'
})

const strengthColor = computed(() => {
  if (strengthScore.value <= 1) return 'bg-red-500'
  if (strengthScore.value <= 3) return 'bg-amber-500'
  return 'bg-emerald-500'
})

const strengthTextColor = computed(() => {
  if (strengthScore.value <= 1) return 'text-red-500'
  if (strengthScore.value <= 3) return 'text-amber-500'
  return 'text-emerald-500'
})

async function handleReset() {
  errorMessage.value = ''
  fieldErrors.token = ''
  fieldErrors.newPassword = ''
  fieldErrors.confirmPassword = ''

  if (!token.value) {
    fieldErrors.token = 'Reset token is required'
    return
  }
  if (!newPassword.value || newPassword.value.length < 8) {
    fieldErrors.newPassword = 'Password must be at least 8 characters long'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    fieldErrors.confirmPassword = 'Passwords do not match'
    return
  }

  isLoading.value = true
  try {
    const res = await api.post('/auth/reset-password', {
      token: token.value,
      new_password: newPassword.value,
    })

    if (res.success) {
      router.push('/login?reset=success')
    } else {
      errorMessage.value = res.error?.message || 'Failed to reset password. The token may be expired or invalid.'
    }
  } catch (err: any) {
    errorMessage.value = err.message || 'An unexpected error occurred.'
  } finally {
    isLoading.value = false
  }
}
</script>
