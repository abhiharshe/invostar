<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Fiscal Years &amp; Accounting Periods
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Define financial calendars, manage monthly soft/hard accounting locks, and year-end closing entries
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        New Fiscal Year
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

    <div
      v-if="errorMsg"
      role="alert"
      class="p-4 rounded-md bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-900/50 flex items-center gap-2 text-xs text-red-800 dark:text-red-300"
    >
      <i class="ri-error-warning-line text-sm" />
      <span>{{ errorMsg }}</span>
    </div>

    <!-- Fiscal Years List -->
    <div class="space-y-6">
      <div v-if="isLoading" class="text-center py-8 text-neutral-400 text-xs">
        Loading fiscal calendar...
      </div>
      <div v-else-if="fiscalYears.length === 0 && !errorMsg" class="text-center py-8 text-neutral-400 text-xs">
        No fiscal years configured.
      </div>

      <div
        v-for="fy in fiscalYears"
        :key="fy.id"
        data-testid="fiscal-year"
        class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-5 shadow-xs space-y-4"
      >
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-3">
            <div class="w-10 h-10 rounded-lg bg-primary-surface dark:bg-primary/20 text-primary dark:text-primary-soft flex items-center justify-center">
              <i class="ri-calendar-line text-xl" />
            </div>
            <div>
              <h2 class="text-sm font-semibold text-neutral-900 dark:text-white">
                {{ fy.name }}
              </h2>
              <p class="text-xs text-neutral-400">
                {{ formatDate(fy.start_date) }} &ndash; {{ formatDate(fy.end_date) }}
              </p>
            </div>
          </div>

          <div class="flex items-center gap-4">
            <BaseBadge :variant="fy.is_closed ? 'neutral' : 'success'" size="sm">
              {{ fy.is_closed ? 'Year Closed' : 'Active Financial Year' }}
            </BaseBadge>
            <BaseButton
              v-if="!fy.is_closed && can('accounting:fiscal_year:manage')"
              variant="outline"
              size="sm"
              icon="ri-lock-line"
              @click="askToClose(fy)"
            >
              Close Year
            </BaseButton>
          </div>
        </div>
        <p v-if="closeError?.id === fy.id" role="alert" class="text-xs text-status-danger">{{ closeError?.message }}</p>

        <!-- 12 Monthly Periods Grid -->
        <div class="pt-2">
          <h3 class="text-xs font-semibold text-neutral-700 dark:text-neutral-300 uppercase tracking-wider mb-2">
            Monthly Accounting Periods
          </h3>
          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-2">
            <div
              v-for="p in fy.periods"
              :key="p.id"
              class="p-2.5 rounded border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-800/40 flex flex-col justify-between"
            >
              <div>
                <p class="text-xs font-medium text-neutral-900 dark:text-white truncate">
                  {{ p.name }}
                </p>
                <div class="mt-1">
                  <BaseBadge
                    :variant="p.status === 'open' ? 'success' : p.status === 'soft_closed' ? 'warning' : 'danger'"
                    size="sm"
                  >
                    {{ p.status === 'open' ? 'Open' : p.status === 'soft_closed' ? 'Soft Lock' : 'Hard Close' }}
                  </BaseBadge>
                </div>
              </div>

              <div v-if="!fy.is_closed" class="mt-2 pt-2 border-t border-neutral-200/60 dark:border-neutral-700/60 flex items-center justify-between text-[11px]">
                <button
                  type="button"
                  class="text-primary hover:underline cursor-pointer"
                  @click="toggleLock(p)"
                >
                  {{ p.status === 'open' ? 'Soft Close' : p.status === 'soft_closed' ? 'Hard Lock' : 'Reopen' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Fiscal Year Drawer -->
    <BaseDrawer
      v-model="isModalOpen"
      title="Create New Fiscal Year"
      size="md"
    >
      <form @submit.prevent="saveFiscalYear" class="space-y-4">
        <p v-if="formError" role="alert" class="text-xs text-red-500">{{ formError }}</p>
        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Fiscal Year Label"
            required
            placeholder="e.g. FY 2026-2027"
            prefix-icon="ri-calendar-event-line"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <BaseInput
              v-model="modalForm.start_date"
              label="Start Date"
              type="date"
              required
            />
          </div>

          <div>
            <BaseInput
              v-model="modalForm.end_date"
              label="End Date"
              type="date"
              required
            />
          </div>
        </div>

        <p class="text-xs text-neutral-500">
          * Creating a fiscal year automatically initializes 12 monthly accounting periods with soft-close locking controls.
        </p>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveFiscalYear">
            Initialize Year
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <BaseConfirmDialog
      v-model="showCloseDialog"
      :title="`Close ${yearToClose?.name}?`"
      :message="`This posts the year-end entry that moves the profit or loss of ${yearToClose?.name} to retained earnings, and locks all of its months. Nothing can be posted to that year afterwards. This cannot be undone.`"
      confirm-text="Close Year Permanently"
      variant="danger"
      :loading="isClosing"
      @confirm="closeYear"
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
import { usePermissions } from '~/composables/usePermissions'

definePageMeta({
  layout: 'settings',
})

interface FiscalYearRef { id: string; name: string }

const api = useApi()
const { can } = usePermissions()
const fiscalYears = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const feedbackMsg = ref('')
const errorMsg = ref('')
const formError = ref('')

function messageOf(res: { error?: { message?: string; details?: unknown } }, fallback: string): string {
  const details = res.error?.details as Record<string, string> | undefined
  return details ? Object.values(details).join('. ') : res.error?.message || fallback
}

const modalForm = reactive({
  name: 'FY 2026',
  start_date: '2026-01-01',
  end_date: '2026-12-31',
})

function formatDate(dateStr: string) {
  if (!dateStr) return ''
  return new Date(dateStr).toLocaleDateString()
}

async function fetchFiscalYears() {
  isLoading.value = true
  errorMsg.value = ''
  const res = await api.get<any[]>('/settings/fiscal-years')
  if (res.success && res.data) fiscalYears.value = res.data
  else errorMsg.value = messageOf(res, 'Could not load fiscal years')
  isLoading.value = false
}

function openCreateModal() {
  modalForm.name = 'FY 2026'
  modalForm.start_date = '2026-01-01'
  modalForm.end_date = '2026-12-31'
  formError.value = ''
  isModalOpen.value = true
}

async function saveFiscalYear() {
  formError.value = ''
  if (!modalForm.name || !modalForm.start_date || !modalForm.end_date) {
    formError.value = 'Enter a label, a start date and an end date'
    return
  }
  isSaving.value = true
  feedbackMsg.value = ''

  const res = await api.post('/settings/fiscal-years', {
    name: modalForm.name,
    start_date: modalForm.start_date,
    end_date: modalForm.end_date,
  })

  if (res.success) {
    isModalOpen.value = false
    await fetchFiscalYears()
    feedbackMsg.value = 'Fiscal year and 12 monthly periods created successfully'
  } else {
    formError.value = messageOf(res, 'The fiscal year was not created')
  }
  isSaving.value = false
}

const showCloseDialog = ref(false)
const isClosing = ref(false)
const yearToClose = ref<FiscalYearRef | null>(null)
const closeError = ref<{ id: string; message: string } | null>(null)

function askToClose(fy: FiscalYearRef) {
  yearToClose.value = fy
  closeError.value = null
  feedbackMsg.value = ''
  showCloseDialog.value = true
}

async function closeYear() {
  const fy = yearToClose.value
  if (!fy || isClosing.value) return
  isClosing.value = true
  const res = await api.post(`/accounting/fiscal-years/${fy.id}/close`)
  isClosing.value = false
  showCloseDialog.value = false
  if (res.success) {
    await fetchFiscalYears()
    feedbackMsg.value = `${fy.name} is closed`
  } else {
    closeError.value = { id: fy.id, message: `${fy.name} was not closed: ${messageOf(res, 'the server did not answer')}` }
  }
}

async function toggleLock(period: any) {
  const nextStatus =
    period.status === 'open'
      ? 'soft_closed'
      : period.status === 'soft_closed'
      ? 'hard_closed'
      : 'open'

  const res = await api.patch(`/settings/fiscal-periods/${period.id}/lock`, {
    status: nextStatus,
  })

  if (res.success) {
    feedbackMsg.value = `Period "${period.name}" status updated to ${nextStatus}`
    await fetchFiscalYears()
  } else {
    errorMsg.value = messageOf(res, `Period "${period.name}" was not updated`)
  }
}

onMounted(() => {
  fetchFiscalYears()
})
</script>
