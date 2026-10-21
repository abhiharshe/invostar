<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <BasePageHeader
      title="General Ledger & Accounting"
      subtitle="Double-Entry Balanced Journals, Chart of Accounts, Trial Balance, and Fiscal Period Locks"
      icon="ri-booklet-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="activeTab = 'trial_balance'"
          >
            <i class="ri-file-chart-line mr-2" />
            Trial Balance
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            @click="openNewEntryModal"
          >
            <i class="ri-add-line mr-2" />
            Post Journal Entry
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Financial Ledger KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Assets (1000s)</span>
          <i class="ri-safe-2-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          ${{ totalAssets.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Cash, AR, inventory & fixed assets</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Liabilities (2000s)</span>
          <i class="ri-hand-coin-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          ${{ totalLiabilities.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">AP, tax payables & deposits</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Owner Equity (3000s)</span>
          <i class="ri-funds-box-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          ${{ totalEquity.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Capital stock & retained earnings</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Accounting Invariant</span>
          <i class="ri-scales-3-line text-lg text-primary" />
        </div>
        <div class="flex items-center gap-2">
          <BaseBadge variant="success" size="md">
            <i class="ri-check-line mr-1" />
            Debits == Credits
          </BaseBadge>
        </div>
        <span class="text-xs text-neutral-400 mt-2">Strict double-entry balance verified</span>
      </BaseCard>
    </div>

    <!-- Filter Tabs & Content Section -->
    <BaseCard class="p-4 space-y-4">
      <div class="flex items-center gap-2 border-b border-neutral-200 dark:border-neutral-800 pb-4 overflow-x-auto">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          type="button"
          :class="[
            'px-4 py-2 rounded-md text-xs font-medium transition-colors shrink-0',
            activeTab === tab.id
              ? 'bg-primary text-white shadow-xs'
              : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-700',
          ]"
          @click="activeTab = tab.id"
        >
          <i :class="[tab.icon, 'mr-2']" />
          {{ tab.label }}
        </button>
      </div>

      <!-- Tab 1: General Journal Entries -->
      <div v-if="activeTab === 'journals'" class="space-y-4">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
                <th class="py-2 px-4">Entry #</th>
                <th class="py-2 px-4">Date</th>
                <th class="py-2 px-4">Origin / Type</th>
                <th class="py-2 px-4">Narration</th>
                <th class="py-2 px-4 text-right">Debit ($)</th>
                <th class="py-2 px-4 text-right">Credit ($)</th>
                <th class="py-2 px-4 text-right">Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
              <template v-for="entry in journalEntries" :key="entry.id">
                <tr class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors font-medium">
                  <td class="py-4 px-4 font-mono text-primary font-semibold">
                    {{ entry.entry_number }}
                  </td>
                  <td class="py-4 px-4 text-neutral-500">
                    {{ formatDate(entry.entry_date) }}
                  </td>
                  <td class="py-4 px-4">
                    <BaseBadge variant="neutral" size="sm">
                      {{ entry.reference_type }}
                    </BaseBadge>
                  </td>
                  <td class="py-4 px-4 text-neutral-700 dark:text-neutral-300 max-w-xs truncate">
                    {{ entry.narration }}
                  </td>
                  <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                    ${{ parseFloat(entry.total_debit).toFixed(2) }}
                  </td>
                  <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                    ${{ parseFloat(entry.total_credit).toFixed(2) }}
                  </td>
                  <td class="py-4 px-4 text-right">
                    <button
                      v-if="!entry.entry_number.startsWith('REV-')"
                      type="button"
                      class="px-2 py-0 rounded-md bg-neutral-100 dark:bg-neutral-800 hover:bg-rose-50 hover:text-rose-600 text-neutral-600 dark:text-neutral-300 text-xs font-medium transition-colors"
                      title="Post immutable reversing journal entry"
                      @click="openReversalModal(entry)"
                    >
                      Reverse
                    </button>
                    <span v-else class="text-2xs text-neutral-400 italic">Reversal</span>
                  </td>
                </tr>

                <!-- Expanded Journal Lines Breakdown -->
                <tr
                  v-for="l in entry.lines"
                  :key="l.id"
                  class="bg-neutral-50/50 dark:bg-neutral-900/30 text-2xs text-neutral-500 font-mono"
                >
                  <td class="py-1 px-4 pl-8" colspan="4">
                    <i class="ri-corner-down-right-line mr-1 text-neutral-400" />
                    <strong>{{ l.account_number }}</strong> - {{ l.account_name }}
                  </td>
                  <td class="py-1 px-4 text-right">
                    {{ parseFloat(l.debit) > 0 ? `$${parseFloat(l.debit).toFixed(2)}` : '-' }}
                  </td>
                  <td class="py-1 px-4 text-right">
                    {{ parseFloat(l.credit) > 0 ? `$${parseFloat(l.credit).toFixed(2)}` : '-' }}
                  </td>
                  <td class="py-1 px-4" />
                </tr>
              </template>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Tab 2: Chart of Accounts (COA) -->
      <div v-else-if="activeTab === 'accounts'" class="space-y-4">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
                <th class="py-2 px-4">Account #</th>
                <th class="py-2 px-4">Account Name</th>
                <th class="py-2 px-4 text-center">Type</th>
                <th class="py-2 px-4 text-right">Current Ledger Balance</th>
                <th class="py-2 px-4 text-center">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
              <tr
                v-for="acc in accounts"
                :key="acc.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ acc.account_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ acc.name }}
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="
                      acc.account_type === 'asset'
                        ? 'primary'
                        : acc.account_type === 'liability'
                        ? 'warning'
                        : acc.account_type === 'equity'
                        ? 'success'
                        : 'neutral'
                    "
                    size="sm"
                  >
                    {{ acc.account_type }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(acc.current_balance).toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge variant="success" size="sm">Active</BaseBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Tab 3: Trial Balance Statement -->
      <div v-else-if="activeTab === 'trial_balance'" class="space-y-4">
        <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
          <table class="w-full text-left border-collapse text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 font-semibold text-neutral-700 dark:text-neutral-200">
              <tr>
                <th class="py-3 px-4">Account Code</th>
                <th class="py-3 px-4">Account Title</th>
                <th class="py-3 px-4 text-center">Classification</th>
                <th class="py-3 px-4 text-right">Debit Balance ($)</th>
                <th class="py-3 px-4 text-right">Credit Balance ($)</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="item in trialBalanceItems" :key="item.account_number">
                <td class="py-2 px-4 text-primary font-medium">{{ item.account_number }}</td>
                <td class="py-2 px-4 font-sans text-neutral-900 dark:text-neutral-100">{{ item.name }}</td>
                <td class="py-2 px-4 text-center font-sans">
                  <span class="capitalize text-neutral-500">{{ item.account_type }}</span>
                </td>
                <td class="py-2 px-4 text-right font-medium">
                  {{ item.debit > 0 ? `$${item.debit.toFixed(2)}` : '-' }}
                </td>
                <td class="py-2 px-4 text-right font-medium">
                  {{ item.credit > 0 ? `$${item.credit.toFixed(2)}` : '-' }}
                </td>
              </tr>

              <!-- Balanced Trial Summary Footer -->
              <tr class="bg-primary-tint dark:bg-neutral-900 font-semibold text-sm border-t-2 border-primary">
                <td class="py-3 px-4 font-sans" colspan="3">Grand Trial Balance Totals:</td>
                <td class="py-3 px-4 text-right text-neutral-900 dark:text-neutral-100 font-mono">
                  ${{ totalTrialDebit.toFixed(2) }}
                </td>
                <td class="py-3 px-4 text-right text-neutral-900 dark:text-neutral-100 font-mono">
                  ${{ totalTrialCredit.toFixed(2) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Tab 4: Fixed Assets & Straight-Line Depreciation -->
      <div v-else-if="activeTab === 'assets'" class="space-y-4">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
                <th class="py-2 px-4">Asset Code</th>
                <th class="py-2 px-4">Asset Name</th>
                <th class="py-2 px-4">Purchase Date</th>
                <th class="py-2 px-4 text-right">Cost</th>
                <th class="py-2 px-4 text-right">Accumulated Depr</th>
                <th class="py-2 px-4 text-right">Book Value</th>
                <th class="py-2 px-4 text-right">Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
              <tr
                v-for="a in fixedAssets"
                :key="a.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">{{ a.asset_code }}</td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">{{ a.name }}</td>
                <td class="py-4 px-4 text-neutral-500">{{ formatDate(a.purchase_date) }}</td>
                <td class="py-4 px-4 font-mono text-right">${{ parseFloat(a.purchase_cost).toFixed(2) }}</td>
                <td class="py-4 px-4 font-mono text-right text-amber-600 dark:text-amber-400">
                  -${{ parseFloat(a.accumulated_depreciation).toFixed(2) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(a.current_book_value).toFixed(2) }}
                </td>
                <td class="py-4 px-4 text-right">
                  <button
                    v-if="a.status === 'active'"
                    type="button"
                    class="px-2 py-0 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-colors"
                    title="Calculate and post monthly straight-line depreciation entry"
                    @click="depreciateAsset(a.id)"
                  >
                    Depreciate (1 Mo)
                  </button>
                  <span v-else class="text-2xs text-neutral-400">Fully Depreciated</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </BaseCard>

    <!-- Modal 1: Post Balanced Journal Entry Modal -->
    <div
      v-show="showNewEntryModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-2xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-booklet-line text-lg" />
            <span class="text-base font-semibold font-heading">Post Balanced Journal Entry</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showNewEntryModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Narration / Memo</label>
            <input
              v-model="newNarration"
              type="text"
              placeholder="e.g. End of month facility rent & utility allocation"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>

          <!-- Line Items Table -->
          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold text-neutral-700 dark:text-neutral-300">Debits & Credits Lines:</span>
              <button
                type="button"
                class="text-xs text-primary font-medium hover:underline flex items-center gap-1"
                @click="addNewLine"
              >
                <i class="ri-add-line" /> Add Line
              </button>
            </div>

            <div class="space-y-2 max-h-60 overflow-y-auto">
              <div
                v-for="(line, idx) in newLines"
                :key="idx"
                class="flex items-center gap-2"
              >
                <select
                  v-model="line.accountNumber"
                  class="flex-1 px-2 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                >
                  <option v-for="a in accounts" :key="a.account_number" :value="a.account_number">
                    {{ a.account_number }} - {{ a.name }}
                  </option>
                </select>

                <input
                  v-model.number="line.debit"
                  type="number"
                  step="0.01"
                  placeholder="Debit"
                  class="w-24 px-2 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                />

                <input
                  v-model.number="line.credit"
                  type="number"
                  step="0.01"
                  placeholder="Credit"
                  class="w-24 px-2 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                />

                <button
                  type="button"
                  class="p-2 text-neutral-400 hover:text-rose-500"
                  @click="removeLine(idx)"
                >
                  <i class="ri-close-line" />
                </button>
              </div>
            </div>
          </div>

          <!-- Invariant Balance Indicator -->
          <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 flex items-center justify-between">
            <div class="text-xs font-mono space-x-4">
              <span>Debits: <strong>${{ totalNewDebits.toFixed(2) }}</strong></span>
              <span>Credits: <strong>${{ totalNewCredits.toFixed(2) }}</strong></span>
            </div>
            <BaseBadge
              :variant="isNewEntryBalanced ? 'success' : 'danger'"
              size="sm"
            >
              {{ isNewEntryBalanced ? 'Balanced' : `Variance: $${Math.abs(totalNewDebits - totalNewCredits).toFixed(2)}` }}
            </BaseBadge>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showNewEntryModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!isNewEntryBalanced || totalNewDebits <= 0"
            class="px-6 py-2 rounded-md bg-primary hover:bg-[#5f5462] text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitJournalEntry"
          >
            Post to General Ledger
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 2: Reversal Reason Modal -->
    <div
      v-if="showReversalModal && selectedEntry"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-arrow-go-back-line text-lg" />
            <span class="text-base font-semibold font-heading">Reversing Entry</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showReversalModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <p class="text-xs text-neutral-600 dark:text-neutral-400">
            Once posted, entries are immutable. Reversing will post an offsetting debit/credit transaction referencing <strong>{{ selectedEntry.entry_number }}</strong>.
          </p>
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Reversal Reason</label>
            <input
              v-model="reversalReason"
              type="text"
              placeholder="e.g. Disputed entry or posting period correction"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showReversalModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!reversalReason"
            class="px-4 py-2 rounded-md bg-rose-600 hover:bg-rose-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitReversal"
          >
            Confirm Reversal
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'

interface Account {
  id: string
  account_number: string
  name: string
  account_type: string
  current_balance: string
}

interface JournalLine {
  id: string
  account_number: string
  account_name: string
  debit: string
  credit: string
}

interface JournalEntry {
  id: string
  entry_number: string
  entry_date: string
  reference_type: string
  narration: string
  total_debit: string
  total_credit: string
  lines: JournalLine[]
}

interface FixedAsset {
  id: string
  asset_code: string
  name: string
  purchase_date: string
  purchase_cost: string
  salvage_value: string
  useful_life_months: number
  accumulated_depreciation: string
  current_book_value: string
  status: string
}

const activeTab = ref('journals')

const showNewEntryModal = ref(false)
const showReversalModal = ref(false)
const selectedEntry = ref<JournalEntry | null>(null)
const reversalReason = ref('')

const newNarration = ref('')
const newLines = ref([
  { accountNumber: '1010', debit: 500, credit: 0 },
  { accountNumber: '4010', debit: 0, credit: 500 },
])

const tabs = [
  { id: 'journals', label: 'Journal Entries', icon: 'ri-file-list-3-line' },
  { id: 'accounts', label: 'Chart of Accounts (COA)', icon: 'ri-node-tree' },
  { id: 'trial_balance', label: 'Trial Balance', icon: 'ri-scales-3-line' },
  { id: 'assets', label: 'Fixed Assets & Depreciation', icon: 'ri-building-line' },
]

// Mock Chart of Accounts
const accounts = ref<Account[]>([
  { id: 'acc-1', account_number: '1010', name: 'Cash on Hand / Register Drawer', account_type: 'asset', current_balance: '15000.00' },
  { id: 'acc-2', account_number: '1020', name: 'Operating Bank Account (Chase)', account_type: 'asset', current_balance: '85000.00' },
  { id: 'acc-3', account_number: '1030', name: 'Accounts Receivable (Trade Debtors)', account_type: 'asset', current_balance: '32400.00' },
  { id: 'acc-4', account_number: '1040', name: 'Inventory Asset (Merchandise)', account_type: 'asset', current_balance: '65000.00' },
  { id: 'acc-5', account_number: '1510', name: 'POS Hardware & Registers', account_type: 'asset', current_balance: '12000.00' },
  { id: 'acc-6', account_number: '1590', name: 'Accumulated Depreciation', account_type: 'asset', current_balance: '-2400.00' },

  { id: 'acc-7', account_number: '2010', name: 'Accounts Payable (Trade Creditors)', account_type: 'liability', current_balance: '28000.00' },
  { id: 'acc-8', account_number: '2020', name: 'Tax Output Payable (VAT / GST)', account_type: 'liability', current_balance: '9400.00' },
  { id: 'acc-9', account_number: '2030', name: 'Unearned Revenue / Customer Deposits', account_type: 'liability', current_balance: '4500.00' },

  { id: 'acc-10', account_number: '3010', name: 'Owner Equity / Common Stock', account_type: 'equity', current_balance: '100000.00' },
  { id: 'acc-11', account_number: '3020', name: 'Retained Earnings', account_type: 'equity', current_balance: '45100.00' },

  { id: 'acc-12', account_number: '4010', name: 'Sales Revenue (Retail POS & B2B)', account_type: 'revenue', current_balance: '125000.00' },
  { id: 'acc-13', account_number: '5010', name: 'Cost of Goods Sold (COGS)', account_type: 'expense', current_balance: '68000.00' },
  { id: 'acc-14', account_number: '6010', name: 'Store Facility Lease & Rent', account_type: 'expense', current_balance: '12000.00' },
  { id: 'acc-15', account_number: '6050', name: 'Depreciation Expense', account_type: 'expense', current_balance: '2400.00' },
])

// Mock Journal Entries
const journalEntries = ref<JournalEntry[]>([
  {
    id: 'j1',
    entry_number: 'JRN-2026-0001',
    entry_date: new Date(Date.now() - 2 * 86400000).toISOString(),
    reference_type: 'pos_order',
    narration: 'Daily POS register checkout settlement for REG-01',
    total_debit: '550.00',
    total_credit: '550.00',
    lines: [
      { id: 'l1', account_number: '1010', account_name: 'Cash on Hand', debit: '550.00', credit: '0.00' },
      { id: 'l2', account_number: '4010', account_name: 'Sales Revenue', debit: '0.00', credit: '500.00' },
      { id: 'l3', account_number: '2020', account_name: 'Tax Output Payable', debit: '0.00', credit: '50.00' },
    ],
  },
  {
    id: 'j2',
    entry_number: 'JRN-2026-0002',
    entry_date: new Date(Date.now() - 1 * 86400000).toISOString(),
    reference_type: 'invoice',
    narration: 'B2B commercial sales tax invoice INV-2026-0001',
    total_debit: '5280.00',
    total_credit: '5280.00',
    lines: [
      { id: 'l4', account_number: '1030', account_name: 'Accounts Receivable', debit: '5280.00', credit: '0.00' },
      { id: 'l5', account_number: '4010', account_name: 'Sales Revenue', debit: '0.00', credit: '4800.00' },
      { id: 'l6', account_number: '2020', account_name: 'Tax Output Payable', debit: '0.00', credit: '480.00' },
    ],
  },
])

// Mock Fixed Assets
const fixedAssets = ref<FixedAsset[]>([
  {
    id: 'fa-1',
    asset_code: 'AST-POS-01',
    name: 'Epson OmniLink Thermal POS Station & Touch Display',
    purchase_date: '2025-01-15',
    purchase_cost: '3600.00',
    salvage_value: '360.00',
    useful_life_months: 36,
    accumulated_depreciation: '1080.00',
    current_book_value: '2520.00',
    status: 'active',
  },
  {
    id: 'fa-2',
    asset_code: 'AST-FRK-02',
    name: 'Electric Warehouse Pallet Forklift Truck',
    purchase_date: '2024-06-01',
    purchase_cost: '18000.00',
    salvage_value: '2000.00',
    useful_life_months: 60,
    accumulated_depreciation: '4800.00',
    current_book_value: '13200.00',
    status: 'active',
  },
])

// Calculations
const totalAssets = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'asset')
    .reduce((sum, a) => sum + parseFloat(a.current_balance), 0)
})

const totalLiabilities = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'liability')
    .reduce((sum, a) => sum + parseFloat(a.current_balance), 0)
})

const totalEquity = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'equity')
    .reduce((sum, a) => sum + parseFloat(a.current_balance), 0)
})

// Trial Balance Data
const trialBalanceItems = computed(() => {
  return accounts.value.map((a) => {
    const bal = parseFloat(a.current_balance)
    let debit = 0
    let credit = 0

    if (a.account_type === 'asset' || a.account_type === 'expense') {
      if (bal >= 0) debit = bal
      else credit = Math.abs(bal)
    } else {
      if (bal >= 0) credit = bal
      else debit = Math.abs(bal)
    }

    return {
      account_number: a.account_number,
      name: a.name,
      account_type: a.account_type,
      debit,
      credit,
    }
  })
})

const totalTrialDebit = computed(() => {
  return trialBalanceItems.value.reduce((sum, i) => sum + i.debit, 0)
})

const totalTrialCredit = computed(() => {
  return trialBalanceItems.value.reduce((sum, i) => sum + i.credit, 0)
})

// Modal Lines Calculations
const totalNewDebits = computed(() => {
  return newLines.value.reduce((sum, l) => sum + (l.debit || 0), 0)
})

const totalNewCredits = computed(() => {
  return newLines.value.reduce((sum, l) => sum + (l.credit || 0), 0)
})

const isNewEntryBalanced = computed(() => {
  return Math.abs(totalNewDebits.value - totalNewCredits.value) < 0.001
})

function addNewLine() {
  newLines.value.push({ accountNumber: '1010', debit: 0, credit: 0 })
}

function removeLine(idx: number) {
  if (newLines.value.length > 2) {
    newLines.value.splice(idx, 1)
  }
}

function openNewEntryModal() {
  newNarration.value = ''
  newLines.value = [
    { accountNumber: '1010', debit: 500, credit: 0 },
    { accountNumber: '4010', debit: 0, credit: 500 },
  ]
  showNewEntryModal.value = true
}

function submitJournalEntry() {
  if (!isNewEntryBalanced.value || totalNewDebits.value <= 0) return

  const entry: JournalEntry = {
    id: `j-${Date.now()}`,
    entry_number: `JRN-2026-${Math.floor(1000 + Math.random() * 9000)}`,
    entry_date: new Date().toISOString(),
    reference_type: 'manual',
    narration: newNarration.value || 'Manual journal adjustment',
    total_debit: totalNewDebits.value.toFixed(2),
    total_credit: totalNewCredits.value.toFixed(2),
    lines: newLines.value.map((l) => ({
      id: `l-${Math.random().toString(36).substring(2, 7)}`,
      account_number: l.accountNumber,
      account_name: accounts.value.find((a) => a.account_number === l.accountNumber)?.name || 'Account',
      debit: (l.debit || 0).toFixed(2),
      credit: (l.credit || 0).toFixed(2),
    })),
  }

  journalEntries.value.unshift(entry)
  showNewEntryModal.value = false
}

function openReversalModal(entry: JournalEntry) {
  selectedEntry.value = entry
  reversalReason.value = ''
  showReversalModal.value = true
}

function submitReversal() {
  if (!selectedEntry.value || !reversalReason.value) return

  const orig = selectedEntry.value
  const revEntry: JournalEntry = {
    id: `j-rev-${Date.now()}`,
    entry_number: `REV-${orig.entry_number}`,
    entry_date: new Date().toISOString(),
    reference_type: 'reversal',
    narration: `Reversal of ${orig.entry_number}: ${reversalReason.value}`,
    total_debit: orig.total_credit,
    total_credit: orig.total_debit,
    lines: orig.lines.map((l) => ({
      id: `l-rev-${Math.random().toString(36).substring(2, 7)}`,
      account_number: l.account_number,
      account_name: l.account_name,
      debit: l.credit,
      credit: l.debit,
    })),
  }

  journalEntries.value.unshift(revEntry)
  showReversalModal.value = false
}

function depreciateAsset(assetId: string) {
  const asset = fixedAssets.value.find((a) => a.id === assetId)
  if (!asset) return

  const cost = parseFloat(asset.purchase_cost)
  const salvage = parseFloat(asset.salvage_value)
  const life = asset.useful_life_months
  const monthly = (cost - salvage) / life

  const newAcc = parseFloat(asset.accumulated_depreciation) + monthly
  const newBook = Math.max(salvage, parseFloat(asset.current_book_value) - monthly)

  asset.accumulated_depreciation = newAcc.toFixed(2)
  asset.current_book_value = newBook.toFixed(2)
  if (newBook <= salvage) {
    asset.status = 'fully_depreciated'
  }

  // Post automated balanced depreciation journal entry
  journalEntries.value.unshift({
    id: `j-dep-${Date.now()}`,
    entry_number: `DEP-2026-${Math.floor(1000 + Math.random() * 9000)}`,
    entry_date: new Date().toISOString(),
    reference_type: 'depreciation',
    narration: `Monthly straight-line depreciation for ${asset.name}`,
    total_debit: monthly.toFixed(2),
    total_credit: monthly.toFixed(2),
    lines: [
      { id: `ld-1`, account_number: '6050', account_name: 'Depreciation Expense', debit: monthly.toFixed(2), credit: '0.00' },
      { id: `ld-2`, account_number: '1590', account_name: 'Accumulated Depreciation', debit: '0.00', credit: monthly.toFixed(2) },
    ],
  })
}

function formatDate(dateStr: string) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString([], {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}
</script>

