<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex items-center justify-between pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Organization Profile
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Manage legal entity profile, commercial trade name, tax registration number, and accounting currency
        </p>
      </div>

      <BaseButton
        variant="primary"
        :loading="isSaving"
        icon="ri-save-line"
        @click="saveProfile"
      >
        Save Changes
      </BaseButton>
    </div>

    <!-- Feedback Alerts -->
    <div
      v-if="successMsg"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ successMsg }}</span>
    </div>

    <div
      v-if="errorMsg"
      class="p-4 rounded-md bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-900/50 flex items-center gap-2 text-xs text-red-800 dark:text-red-300"
    >
      <i class="ri-error-warning-line text-sm" />
      <span>{{ errorMsg }}</span>
    </div>

    <!-- Form Grid -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-6">
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <BaseInput
            v-model="form.name"
            label="Organization Legal / Trade Name"
            required
            placeholder="e.g. Invostar Commercial Group"
            prefix-icon="ri-building-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="form.code"
            label="Organization System Code"
            disabled
            readonly
            hint="System assigned tenant identifier"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div>
          <BaseInput
            v-model="form.tax_id"
            label="Tax Registration Number (GSTIN / VAT / EIN)"
            placeholder="e.g. 27AAAAA0000A1Z5"
            prefix-icon="ri-article-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="form.currency_code"
            label="Base Accounting Currency Code"
            required
            placeholder="e.g. INR, USD, EUR, GBP"
            prefix-icon="ri-money-dollar-circle-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="form.timezone"
            label="Operating Timezone"
            placeholder="e.g. Asia/Kolkata, America/New_York, UTC"
            prefix-icon="ri-time-line"
          />
        </div>

        <div>
          <BaseInput
            v-model.number="form.fiscal_year_start_month"
            label="Fiscal Year Start Month (1 = January, 4 = April)"
            type="number"
            min="1"
            max="12"
            required
            prefix-icon="ri-calendar-line"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const isSaving = ref(false)
const successMsg = ref('')
const errorMsg = ref('')

const form = reactive({
  name: '',
  code: '',
  tax_id: '',
  currency_code: 'INR',
  timezone: 'UTC',
  fiscal_year_start_month: 1,
})

async function fetchProfile() {
  try {
    const res = await api.get<any>('/settings/organization')
    if (res.success && res.data) {
      form.name = res.data.name || ''
      form.code = res.data.code || ''
      form.tax_id = res.data.tax_id || ''
      form.currency_code = res.data.currency_code || 'INR'
      form.timezone = res.data.timezone || 'UTC'
      form.fiscal_year_start_month = res.data.fiscal_year_start_month || 1
    }
  } catch (err: any) {
    errorMsg.value = err.message || 'Failed to load organization profile'
  }
}

async function saveProfile() {
  successMsg.value = ''
  errorMsg.value = ''
  isSaving.value = true

  try {
    const res = await api.put('/settings/organization', {
      name: form.name,
      tax_id: form.tax_id,
      currency_code: form.currency_code,
      timezone: form.timezone,
      fiscal_year_start_month: form.fiscal_year_start_month,
    })

    if (res.success) {
      successMsg.value = 'Organization profile updated successfully'
    } else {
      errorMsg.value = res.error?.message || 'Failed to update organization profile'
    }
  } catch (err: any) {
    errorMsg.value = err.message || 'An error occurred while saving'
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchProfile()
})
</script>
