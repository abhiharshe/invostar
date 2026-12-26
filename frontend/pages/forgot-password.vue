<template>
  <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg shadow-sm p-6 sm:p-8">
    <!-- Header -->
    <div class="mb-6 text-center">
      <div class="w-12 h-12 rounded-full bg-primary-surface dark:bg-primary/20 text-primary dark:text-primary-soft mx-auto flex items-center justify-center mb-4">
        <i class="ri-key-2-line text-2xl" />
      </div>
      <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
        Reset Your Password
      </h1>
      <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
        Enter your registered email and we'll send you secure recovery instructions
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

    <!-- Success Confirmation State -->
    <div
      v-if="isSubmitted"
      class="space-y-4"
    >
      <div class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 text-xs text-emerald-800 dark:text-emerald-300">
        <div class="flex items-center gap-2 font-medium mb-1">
          <i class="ri-checkbox-circle-line text-emerald-600 dark:text-emerald-400 text-sm" />
          <span>Recovery Instructions Sent</span>
        </div>
        <p class="leading-relaxed">
          If an account exists for <span class="font-semibold">{{ email }}</span>, a password reset link has been dispatched.
        </p>
      </div>

      <p class="text-xs text-neutral-500 dark:text-neutral-400 text-center">
        Didn't receive an email? Check your spam folder or try again in 5 minutes.
      </p>

      <div class="pt-2">
        <NuxtLink to="/login" class="block">
          <BaseButton variant="outline" class="w-full" icon="ri-arrow-left-line">
            Back to Sign In
          </BaseButton>
        </NuxtLink>
      </div>
    </div>

    <!-- Input Form -->
    <form v-else @submit.prevent="handleSubmit" class="space-y-4">
      <div>
        <BaseInput
          v-model="organizationCode"
          label="Organization Code (Optional)"
          placeholder="e.g. INVOSTAR-CORP"
          prefix-icon="ri-building-line"
        />
      </div>

      <div>
        <BaseInput
          v-model="email"
          label="Account Email Address"
          type="email"
          required
          placeholder="admin@invostar.io"
          prefix-icon="ri-mail-line"
          :error="fieldError"
        />
      </div>

      <div class="pt-2">
        <BaseButton
          type="submit"
          variant="primary"
          class="w-full"
          :loading="isLoading"
          icon="ri-mail-send-line"
        >
          Send Reset Link
        </BaseButton>
      </div>

      <div class="text-center pt-2">
        <NuxtLink
          to="/login"
          class="text-xs font-normal text-neutral-500 hover:text-neutral-900 dark:hover:text-neutral-200 transition-colors inline-flex items-center gap-1"
        >
          <i class="ri-arrow-left-line" />
          Return to Sign In
        </NuxtLink>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'

definePageMeta({
  layout: 'auth',
})

const api = useApi()

const email = ref('')
const organizationCode = ref('')
const isLoading = ref(false)
const isSubmitted = ref(false)
const errorMessage = ref('')
const fieldError = ref('')

async function handleSubmit() {
  errorMessage.value = ''
  fieldError.value = ''

  if (!email.value) {
    fieldError.value = 'Email address is required'
    return
  }

  isLoading.value = true
  try {
    const res = await api.post('/auth/forgot-password', {
      email: email.value,
      organization_code: organizationCode.value || undefined,
    })

    if (res.success) {
      isSubmitted.value = true
    } else {
      errorMessage.value = res.error?.message || 'Failed to process request. Please try again.'
    }
  } catch (err: any) {
    errorMessage.value = err.message || 'An unexpected error occurred.'
  } finally {
    isLoading.value = false
  }
}
</script>
