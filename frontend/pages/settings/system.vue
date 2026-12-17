<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex items-center justify-between pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          System Preferences &amp; Configuration
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          4-tier hierarchical policy configuration for POS billing, invoice prefixes, and inventory safeguards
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

    <!-- Settings Forms Grid -->
    <div class="space-y-6">
      <!-- Section 1: POS Billing & Cashier Controls -->
      <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg p-6 space-y-4">
        <div class="flex items-center gap-2 pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <i class="ri-shopping-cart-2-line text-[#766a7a] text-lg" />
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
                  class="text-[#766a7a] focus:ring-[#766a7a]"
                />
                <span>Strict (Block checkout if stock &le; 0)</span>
              </label>
              <label class="flex items-center gap-2 text-xs cursor-pointer">
                <input
                  v-model="form['pos.prevent_negative_stock'].value"
                  type="radio"
                  :value="false"
                  class="text-[#766a7a] focus:ring-[#766a7a]"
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
          <i class="ri-file-text-line text-[#766a7a] text-lg" />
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
const feedbackMsg = ref('')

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
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    const res = await api.put('/settings/system', form)
    if (res.success) {
      feedbackMsg.value = 'System configuration preferences saved successfully'
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchSettings()
})
</script>
