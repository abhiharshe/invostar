<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex items-center justify-between pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          System Preferences &amp; Configuration
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Branding, date and time, printed documents, POS billing and document prefixes
        </p>
      </div>

      <BaseButton
        variant="primary"
        :loading="isSaving"
        icon="ri-save-line"
        @click="saveSettings"
      >
        Save Preferences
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

    <div
      v-if="errorMsg"
      role="alert"
      class="p-4 rounded-md bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-900/50 flex items-center gap-2 text-xs text-red-800 dark:text-red-300"
    >
      <i class="ri-error-warning-line text-sm" />
      <span>{{ errorMsg }}</span>
    </div>

    <!-- Settings Forms Grid -->
    <div class="space-y-6">
      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-image-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Logos</h2>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <LogoUpload kind="app" label="Application logo" hint="Shown in the sidebar. Square works best. PNG, JPEG or WebP, up to 512 KB." />
          <LogoUpload kind="document" label="Document logo" hint="Printed on tax invoices, quotations and purchase orders." />
          <LogoUpload kind="receipt" label="POS receipt logo" hint="Black and white prints best. Uses the document logo when empty." />
        </div>
      </div>

      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-palette-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Appearance</h2>
        </div>
        <div role="group" aria-label="Colour scheme" class="flex flex-wrap gap-2">
          <button
            v-for="scheme in schemeChoices"
            :key="scheme.id"
            type="button"
            :data-testid="`scheme-${scheme.id}`"
            :aria-pressed="locale.color_scheme === scheme.id"
            class="flex items-center gap-2 px-4 py-2 rounded-md border text-xs font-medium text-neutral-700 dark:text-neutral-300 cursor-pointer"
            :class="locale.color_scheme === scheme.id ? 'border-primary ring-2 ring-primary' : 'border-neutral-200 dark:border-neutral-700'"
            @click="locale.color_scheme = scheme.id"
          >
            <span
              class="w-4 h-4 rounded-full bg-primary"
              :data-theme="scheme.id"
              :style="scheme.id === 'custom' ? { '--color-primary': locale.primary_color } : undefined"
            />
            {{ scheme.label }}
          </button>
        </div>
        <div v-if="locale.color_scheme === 'custom'" class="space-y-2">
          <label class="flex items-center gap-4 text-xs font-medium text-neutral-700 dark:text-neutral-300">
            Primary colour
            <input v-model="locale.primary_color" type="color" class="w-16 h-8 p-0 rounded-md border border-neutral-200 dark:border-neutral-700 bg-transparent cursor-pointer">
            <span class="font-mono text-neutral-500 dark:text-neutral-400">{{ locale.primary_color }}</span>
          </label>
          <p v-if="colorError" role="alert" class="text-xs text-red-500">{{ colorError }}</p>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <BaseSelect v-model="locale.default_color_mode" label="Default mode" :options="colorModeOptions" :searchable="false" />
        </div>
        <p class="text-xs text-neutral-500 dark:text-neutral-400">
          Applies to every screen for everyone in the organization once saved. People can still switch light or dark for themselves from the header.
        </p>
      </div>

      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-time-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Date &amp; Time</h2>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <BaseSelect v-model="locale.timezone" label="Time zone" :options="timezoneOptions" />
          <BaseSelect v-model="locale.date_format" label="Date format" :options="dateFormatOptions" :searchable="false" />
          <BaseSelect v-model="locale.time_format" label="Time format" :options="timeFormatOptions" :searchable="false" />
        </div>
        <p class="text-xs text-neutral-500 dark:text-neutral-400">
          Printed documents will show: {{ formatDateTimeIn(now, locale) }}
        </p>
      </div>

      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-printer-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Business Details on Printed Documents</h2>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <BaseTextarea v-model="locale.address" label="Business address" :rows="4" />
          <BaseTextarea v-model="locale.payment_instructions" label="Payment instructions (tax invoice)" :rows="4" hint="Bank name, account and reference. Left off the invoice when empty." />
          <BaseInput v-model="locale.phone" label="Business phone" prefix-icon="ri-phone-line" />
          <BaseInput v-model="locale.email" label="Business email" type="email" prefix-icon="ri-mail-line" />
        </div>
        <p class="text-xs text-neutral-500 dark:text-neutral-400">
          Company name and tax ID come from the Organization Profile.
        </p>
      </div>

      <!-- Section 1: POS Billing & Cashier Controls -->
      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-shopping-cart-2-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-white">
            High-Speed POS &amp; Checkout Counter Preferences
          </h2>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
              Prevent Checkout On Negative Stock
            </label>
            <div class="flex items-center gap-3 pt-1">
              <label class="flex items-center gap-2 text-xs cursor-pointer">
                <input
                  v-model="form['pos.prevent_negative_stock'].value"
                  type="radio"
                  :value="true"
                  class="text-primary focus:ring-primary"
                />
                <span>Strict (Block checkout if stock &le; 0)</span>
              </label>
              <label class="flex items-center gap-2 text-xs cursor-pointer">
                <input
                  v-model="form['pos.prevent_negative_stock'].value"
                  type="radio"
                  :value="false"
                  class="text-primary focus:ring-primary"
                />
                <span>Permissive (Allow negative balance)</span>
              </label>
            </div>
          </div>

          <div>
            <BaseInput
              v-model.number="form['pos.scanner_debounce_ms'].value"
              label="Hardware Barcode Scanner Wedge Threshold (ms)"
              type="number"
              min="20"
              max="100"
              hint="Keys arriving &lt; 40ms captured as barcode"
            />
          </div>

          <div>
            <BaseInput
              v-model="form['pos.receipt_footer_text'].value"
              label="Thermal Receipt Custom Footer Message"
              placeholder="Thank you for shopping at Invostar!"
              prefix-icon="ri-message-3-line"
            />
          </div>

          <div>
            <BaseInput
              v-model="form['pos.drawer_kick_code'].value"
              label="ESC/POS Cash Drawer Kick Code"
              placeholder="27,112,0,50,250"
              prefix-icon="ri-terminal-box-line"
            />
          </div>
        </div>
      </div>

      <!-- Section 2: Invoicing & Document Sequences -->
      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-file-text-line text-primary text-lg" />
          <h2 class="text-sm font-semibold text-neutral-900 dark:text-white">
            Document Prefixes &amp; Billing Sequences
          </h2>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <BaseInput
              v-model="form['billing.invoice_prefix'].value"
              label="Tax Invoice Prefix"
              placeholder="INV-"
              prefix-icon="ri-hashtag"
            />
          </div>

          <div>
            <BaseInput
              v-model="form['billing.quote_prefix'].value"
              label="Quotation / Estimate Prefix"
              placeholder="QT-"
              prefix-icon="ri-hashtag"
            />
          </div>

          <div>
            <BaseInput
              v-model="form['billing.credit_note_prefix'].value"
              label="Credit Note Prefix"
              placeholder="CN-"
              prefix-icon="ri-hashtag"
            />
          </div>
        </div>
      </div>
    </div>

    <DatabaseBackup v-if="authStore.isSuperadmin" />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseSelect from '~/components/common/BaseSelect.vue'
import BaseTextarea from '~/components/common/BaseTextarea.vue'
import LogoUpload from '~/components/settings/LogoUpload.vue'
import DatabaseBackup from '~/components/settings/DatabaseBackup.vue'
import { useAuthStore } from '~/stores/auth'
import { useBrandingStore } from '~/stores/branding'
import { formatDateTimeIn } from '~/utils/datetime'
import { COLOR_SCHEMES, contrastWithWhite, MIN_CONTRAST } from '~/utils/theme'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const authStore = useAuthStore()
const isSaving = ref(false)
const feedbackMsg = ref('')
const errorMsg = ref('')
const branding = useBrandingStore()
const now = new Date()
// Saving before the current values arrive would overwrite them with the defaults.
const isLoaded = ref(false)

const locale = reactive({
  address: '',
  phone: '',
  email: '',
  payment_instructions: '',
  timezone: 'UTC',
  date_format: 'DD MMM YYYY',
  time_format: '12h',
  color_scheme: 'plum',
  primary_color: '#766a7a',
  default_color_mode: 'system',
})

const schemeChoices = [...COLOR_SCHEMES, { id: 'custom', label: 'Custom' }]
const colorModeOptions = [
  { value: 'system', label: 'Follow the device' },
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
]
const colorError = computed(() =>
  locale.color_scheme === 'custom' && contrastWithWhite(locale.primary_color) < MIN_CONTRAST
    ? 'Too light for white button text. Choose a darker colour.'
    : '',
)

const timezoneOptions = computed(() =>
  [...new Set(['UTC', locale.timezone, ...Intl.supportedValuesOf('timeZone')])].map(z => ({ value: z, label: z })),
)
const dateFormatOptions = ['DD/MM/YYYY', 'MM/DD/YYYY', 'YYYY-MM-DD', 'DD MMM YYYY'].map(f => ({ value: f, label: f }))
const timeFormatOptions = [
  { value: '12h', label: '12-hour' },
  { value: '24h', label: '24-hour' },
]

async function fetchBranding() {
  if (!(await branding.load())) {
    errorMsg.value = 'Could not load preferences. Reload the page before saving.'
    return
  }
  for (const key of Object.keys(locale) as (keyof typeof locale)[]) {
    locale[key] = branding.data[key] || locale[key]
  }
  isLoaded.value = true
}

const form = reactive<Record<string, { value: any; data_type: string; category: string }>>({
  'pos.prevent_negative_stock': { value: true, data_type: 'boolean', category: 'pos' },
  'pos.scanner_debounce_ms': { value: 40, data_type: 'number', category: 'pos' },
  'pos.receipt_footer_text': { value: 'Thank you for shopping with us!', data_type: 'string', category: 'pos' },
  'pos.drawer_kick_code': { value: '27,112,0,50,250', data_type: 'string', category: 'pos' },
  'billing.invoice_prefix': { value: 'INV-', data_type: 'string', category: 'billing' },
  'billing.quote_prefix': { value: 'QT-', data_type: 'string', category: 'billing' },
  'billing.credit_note_prefix': { value: 'CN-', data_type: 'string', category: 'billing' },
})

async function fetchSettings() {
  try {
    const res = await api.get<any[]>('/settings/system')
    if (res.success && res.data) {
      for (const item of res.data) {
        if (form[item.setting_key]) {
          form[item.setting_key].value = item.setting_value
        }
      }
    }
  } catch (err: any) {
    console.error(err)
  }
}

async function saveSettings() {
  if (!isLoaded.value || colorError.value) return
  isSaving.value = true
  feedbackMsg.value = ''
  errorMsg.value = ''

  let res = await api.put('/settings/branding', locale)
  if (res.success) res = await api.put('/settings/system', form)
  if (res.success) {
    await branding.load()
    feedbackMsg.value = 'System configuration preferences saved successfully'
  } else {
    errorMsg.value = res.error?.details
      ? Object.values(res.error.details as Record<string, string>).join('. ')
      : res.error?.message || 'Preferences were not saved'
  }
  isSaving.value = false
}

onMounted(() => {
  fetchSettings()
  fetchBranding()
})
</script>
