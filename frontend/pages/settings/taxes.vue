<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Dynamic Multi-Tax Engine"
      subtitle="Statutory Tax Rates, Split GST Rules, Compound Cascading Taxes, and Jurisdiction Mappings"
      icon="ri-percent-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="activeTab = 'sandbox'"
          >
            <i class="ri-calculator-line mr-2" />
            Live Tax Sandbox
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            @click="openCreateRateModal"
          >
            <i class="ri-add-line mr-2" />
            New Tax Rate
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- KPI Summary Grid -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Active Tax Groups</span>
          <i class="ri-stack-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ groups.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Bundled jurisdiction rules</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Statutory Tax Rates</span>
          <i class="ri-scales-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          {{ rates.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">VAT, CGST, SGST, IGST, Cess</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Product Categories</span>
          <i class="ri-price-tag-3-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ categories.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Assigned tax brackets</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Calculation Precision</span>
          <i class="ri-compass-3-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          4 Decimals
        </div>
        <span class="text-xs text-neutral-400 mt-2">Banker's Half-Up standard</span>
      </BaseCard>
    </div>

    <!-- Navigation Tabs -->
    <BaseCard class="p-4 space-y-4">
      <div class="flex items-center gap-2 border-b border-neutral-200 dark:border-neutral-800 pb-4 overflow-x-auto">
        <button
          v-for="t in tabs"
          :key="t.id"
          type="button"
          :class="[
            'px-4 py-2 rounded-md text-xs font-medium transition-colors shrink-0',
            activeTab === t.id
              ? 'bg-primary text-white shadow-xs'
              : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-700',
          ]"
          @click="activeTab = t.id"
        >
          <i :class="[t.icon, 'mr-2']" />
          {{ t.label }}
        </button>
      </div>

      <!-- Tab 1: Tax Groups & Bundles -->
      <div v-if="activeTab === 'groups'" class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Group Name</th>
              <th class="py-2 px-4">Code</th>
              <th class="py-2 px-4">Member Tax Rates</th>
              <th class="py-2 px-4 text-center">Pricing Mode Default</th>
              <th class="py-2 px-4 text-center">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <tr
              v-for="g in groups"
              :key="g.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
            >
              <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                {{ g.name }}
              </td>
              <td class="py-4 px-4 font-mono text-primary font-medium">
                {{ g.code }}
              </td>
              <td class="py-4 px-4">
                <div class="flex flex-wrap gap-2">
                  <span
                    v-for="r in g.rates"
                    :key="r.code"
                    class="px-2 py-0 rounded-md bg-neutral-100 dark:bg-neutral-800 font-mono text-neutral-700 dark:text-neutral-300"
                  >
                    {{ r.name }} ({{ r.rate }}%)
                  </span>
                </div>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge :variant="g.is_inclusive ? 'primary' : 'neutral'" size="sm">
                  {{ g.is_inclusive ? 'Tax Inclusive' : 'Tax Exclusive' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge variant="success" size="sm">Active</BaseBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Tab 2: Individual Statutory Rates -->
      <div v-else-if="activeTab === 'rates'" class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Rate Name</th>
              <th class="py-2 px-4">Code</th>
              <th class="py-2 px-4 text-right">Percentage Rate</th>
              <th class="py-2 px-4 text-center">Compound Type</th>
              <th class="py-2 px-4 text-center">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <tr
              v-for="rate in rates"
              :key="rate.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
            >
              <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                {{ rate.name }}
              </td>
              <td class="py-4 px-4 font-mono text-primary font-medium">
                {{ rate.code }}
              </td>
              <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                {{ rate.rate.toFixed(2) }}%
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge :variant="rate.is_compound ? 'warning' : 'neutral'" size="sm">
                  {{ rate.is_compound ? 'Compound / Cascading' : 'Flat Component' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge variant="success" size="sm">Active</BaseBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Tab 3: Categories & Brackets -->
      <div v-else-if="activeTab === 'categories'" class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Category Name</th>
              <th class="py-2 px-4">Code</th>
              <th class="py-2 px-4">Description</th>
              <th class="py-2 px-4 text-center">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <tr
              v-for="cat in categories"
              :key="cat.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
            >
              <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                {{ cat.name }}
              </td>
              <td class="py-4 px-4 font-mono text-primary font-medium">
                {{ cat.code }}
              </td>
              <td class="py-4 px-4 text-neutral-500">
                {{ cat.description }}
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge variant="success" size="sm">Active</BaseBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Tab 4: Interactive Live Tax Sandbox -->
      <div v-else-if="activeTab === 'sandbox'" class="space-y-6 pt-2">
        <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
          <!-- Sandbox Inputs -->
          <div class="p-6 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-900/50 space-y-4">
            <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 block">
              Test Calculation Parameters
            </span>

            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Input Amount ($)</label>
              <input
                v-model.number="sandboxAmount"
                type="number"
                step="0.01"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-base font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              />
            </div>

            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Pricing Mode</label>
              <div class="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  :class="[
                    'px-4 py-2 rounded-md text-xs font-medium border transition-colors',
                    sandboxMode === 'exclusive'
                      ? 'bg-primary text-white border-primary shadow-xs'
                      : 'bg-white dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 border-neutral-300 dark:border-neutral-700',
                  ]"
                  @click="sandboxMode = 'exclusive'"
                >
                  Tax-Exclusive (B2B)
                </button>
                <button
                  type="button"
                  :class="[
                    'px-4 py-2 rounded-md text-xs font-medium border transition-colors',
                    sandboxMode === 'inclusive'
                      ? 'bg-primary text-white border-primary shadow-xs'
                      : 'bg-white dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 border-neutral-300 dark:border-neutral-700',
                  ]"
                  @click="sandboxMode = 'inclusive'"
                >
                  Tax-Inclusive (POS Retail)
                </button>
              </div>
            </div>

            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Select Tax Group / Jurisdiction</label>
              <select
                v-model="selectedTaxGroupCode"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              >
                <option v-for="g in groups" :key="g.code" :value="g.code">
                  {{ g.name }}
                </option>
              </select>
            </div>

            <div class="flex items-center gap-2 pt-2">
              <input
                id="exempt"
                v-model="isCustomerExempt"
                type="checkbox"
                class="rounded text-primary focus:ring-primary"
              />
              <label for="exempt" class="text-xs text-neutral-700 dark:text-neutral-300">
                Customer is Tax-Exempt (Applies 0.00% Statutory Rate)
              </label>
            </div>
          </div>

          <!-- Sandbox Live Outputs -->
          <div class="p-6 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 flex flex-col justify-between space-y-4">
            <div>
              <div class="flex items-center justify-between pb-4 border-b border-neutral-100 dark:border-neutral-800">
                <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Engine Computation Result</span>
                <BaseBadge variant="primary" size="sm">{{ sandboxMode }}</BaseBadge>
              </div>

              <div class="mt-4 space-y-3">
                <div class="flex justify-between text-xs text-neutral-600 dark:text-neutral-400">
                  <span>Net Taxable Base:</span>
                  <span class="font-mono font-medium text-neutral-900 dark:text-neutral-100">
                    ${{ calculatedResult.taxableBase.toFixed(2) }}
                  </span>
                </div>

                <div class="flex justify-between text-xs text-neutral-600 dark:text-neutral-400">
                  <span>Total Calculated Tax:</span>
                  <span class="font-mono font-medium text-primary">
                    +${{ calculatedResult.totalTax.toFixed(2) }}
                  </span>
                </div>

                <!-- Breakdown of Component lines -->
                <div class="p-4 rounded-md bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 space-y-1">
                  <span class="text-2xs font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Tax Component Breakdown:</span>
                  <div
                    v-for="c in calculatedResult.components"
                    :key="c.code"
                    class="flex justify-between text-xs font-mono"
                  >
                    <span>{{ c.name }} ({{ c.rate }}%):</span>
                    <span class="font-medium">${{ c.amount.toFixed(2) }}</span>
                  </div>
                </div>

                <div class="pt-4 border-t border-neutral-200 dark:border-neutral-800 flex justify-between items-center">
                  <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Final Gross Total:</span>
                  <span class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                    ${{ calculatedResult.finalTotal.toFixed(2) }}
                  </span>
                </div>
              </div>
            </div>

            <div class="text-2xs text-neutral-400 font-mono">
              Formula verified: {{ sandboxMode === 'inclusive' ? 'Base = Gross / (1 + r)' : 'Total = Base + (Base * r)' }}
            </div>
          </div>
        </div>
      </div>
    </BaseCard>

    <!-- Modal: New Statutory Tax Rate -->
    <div
      v-show="showRateModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-percent-line text-lg" />
            <span class="text-base font-semibold font-heading">New Statutory Tax Rate</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showRateModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Rate Name</label>
            <input
              v-model="newRateName"
              type="text"
              placeholder="e.g. Provincial Sales Tax (PST 7%)"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Rate Code</label>
            <input
              v-model="newRateCode"
              type="text"
              placeholder="e.g. PST_7"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono uppercase text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Percentage Rate (%)</label>
            <input
              v-model.number="newRatePercent"
              type="number"
              step="0.01"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>

          <div class="flex items-center gap-2 pt-2">
            <input
              id="compound"
              v-model="newRateIsCompound"
              type="checkbox"
              class="rounded text-primary focus:ring-primary"
            />
            <label for="compound" class="text-xs text-neutral-700 dark:text-neutral-300">
              Compound Rate (Calculated on top of Subtotal + Base Taxes)
            </label>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showRateModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!newRateName || !newRatePercent"
            class="px-4 py-2 rounded-md bg-primary hover:bg-[#5f5462] text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitRate"
          >
            Save Rate
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'

const activeTab = ref('groups')
const showRateModal = ref(false)

// Rate form state
const newRateName = ref('')
const newRateCode = ref('')
const newRatePercent = ref<number | undefined>(undefined)
const newRateIsCompound = ref(false)

// Sandbox state
const sandboxAmount = ref<number>(100.00)
const sandboxMode = ref<'exclusive' | 'inclusive'>('exclusive')
const selectedTaxGroupCode = ref('INTRA_STATE')
const isCustomerExempt = ref(false)

const tabs = [
  { id: 'groups', label: 'Tax Groups & Bundles', icon: 'ri-stack-line' },
  { id: 'rates', label: 'Statutory Rates', icon: 'ri-scales-line' },
  { id: 'categories', label: 'Categories & Brackets', icon: 'ri-price-tag-3-line' },
  { id: 'sandbox', label: 'Tax Sandbox', icon: 'ri-calculator-line' },
]

// Mock Tax Data
const categories = ref([
  { id: 'cat-1', name: 'Standard Commercial Goods', code: 'STANDARD_RATE', description: 'Standard 18% GST / 10% VAT category' },
  { id: 'cat-2', name: 'Essential Groceries & Food', code: 'REDUCED_RATE', description: 'Reduced 5% rate for staple foodstuffs' },
  { id: 'cat-3', name: 'Zero-Rated Exports', code: 'ZERO_EXPORT', description: 'Cross-border trade exempt from domestic VAT' },
])

const rates = ref([
  { id: 'r1', name: 'Central GST (CGST 9%)', code: 'CGST_9', rate: 9.0, is_compound: false },
  { id: 'r2', name: 'State GST (SGST 9%)', code: 'SGST_9', rate: 9.0, is_compound: false },
  { id: 'r3', name: 'Integrated GST (IGST 18%)', code: 'IGST_18', rate: 18.0, is_compound: false },
  { id: 'r4', name: 'Value Added Tax (VAT 10%)', code: 'VAT_10', rate: 10.0, is_compound: false },
  { id: 'r5', name: 'Luxury Cess (12% Compound)', code: 'CESS_12', rate: 12.0, is_compound: true },
])

const groups = ref([
  {
    id: 'g1',
    name: 'Domestic Intra-State (CGST 9% + SGST 9%)',
    code: 'INTRA_STATE',
    is_inclusive: false,
    rates: [
      { name: 'CGST', code: 'CGST_9', rate: 9.0, is_compound: false },
      { name: 'SGST', code: 'SGST_9', rate: 9.0, is_compound: false },
    ],
  },
  {
    id: 'g2',
    name: 'Inter-State Commercial (IGST 18%)',
    code: 'INTER_STATE',
    is_inclusive: false,
    rates: [
      { name: 'IGST', code: 'IGST_18', rate: 18.0, is_compound: false },
    ],
  },
  {
    id: 'g3',
    name: 'Standard Retail VAT 10%',
    code: 'VAT_STANDARD',
    is_inclusive: true,
    rates: [
      { name: 'VAT', code: 'VAT_10', rate: 10.0, is_compound: false },
    ],
  },
  {
    id: 'g4',
    name: 'VAT 10% + Luxury Cess 12% (Compound)',
    code: 'COMPOUND_LUXURY',
    is_inclusive: false,
    rates: [
      { name: 'VAT', code: 'VAT_10', rate: 10.0, is_compound: false },
      { name: 'Luxury Cess', code: 'CESS_12', rate: 12.0, is_compound: true },
    ],
  },
])

// Live Sandbox Calculator
const calculatedResult = computed(() => {
  const amt = sandboxAmount.value || 0
  if (isCustomerExempt.value) {
    return {
      taxableBase: amt,
      totalTax: 0,
      finalTotal: amt,
      components: [],
    }
  }

  const group = groups.value.find((g) => g.code === selectedTaxGroupCode.value) || groups.value[0]

  if (sandboxMode.value === 'exclusive') {
    let runningBase = amt
    let totalTax = 0
    const comps = []

    // Pass 1: non-compound
    for (const r of group.rates) {
      if (r.is_compound) continue
      const compTax = (amt * r.rate) / 100
      totalTax += compTax
      comps.push({ name: r.name, code: r.code, rate: r.rate, amount: compTax })
    }

    // Pass 2: compound
    for (const r of group.rates) {
      if (!r.is_compound) continue
      const compTax = ((runningBase + totalTax) * r.rate) / 100
      totalTax += compTax
      comps.push({ name: r.name, code: r.code, rate: r.rate, amount: compTax })
    }

    return {
      taxableBase: amt,
      totalTax,
      finalTotal: amt + totalTax,
      components: comps,
    }
  } else {
    // Tax-inclusive reverse formula: Base = Gross / (1 + total_rate / 100)
    const totalRate = group.rates.reduce((sum, r) => sum + r.rate, 0)
    const taxableBase = amt / (1 + totalRate / 100)
    const totalTax = amt - taxableBase
    const comps = group.rates.map((r) => ({
      name: r.name,
      code: r.code,
      rate: r.rate,
      amount: (taxableBase * r.rate) / 100,
    }))

    return {
      taxableBase,
      totalTax,
      finalTotal: amt,
      components: comps,
    }
  }
})

function openCreateRateModal() {
  newRateName.value = ''
  newRateCode.value = ''
  newRatePercent.value = undefined
  newRateIsCompound.value = false
  showRateModal.value = true
}

function submitRate() {
  if (!newRateName.value || !newRatePercent.value) return
  rates.value.push({
    id: `r-${Date.now()}`,
    name: newRateName.value,
    code: newRateCode.value || `TAX_${newRatePercent.value}`,
    rate: newRatePercent.value,
    is_compound: newRateIsCompound.value,
  })
  showRateModal.value = false
}
</script>

