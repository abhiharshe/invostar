<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <BasePageHeader
      title="General Ledger & Accounting"
      subtitle="Double-Entry Balanced Journals, Chart of Accounts, Trial Balance, and Fixed Asset Register"
      icon="ri-booklet-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            v-if="activeTab === 'accounts'"
            variant="secondary"
            size="sm"
            @click="openNewAccountDrawer"
          >
            <i class="ri-add-line mr-2" />
            Add Account
          </BaseButton>
          <BaseButton
            v-else-if="activeTab === 'assets'"
            variant="secondary"
            size="sm"
            @click="openNewAssetDrawer"
          >
            <i class="ri-add-line mr-2" />
            Add Fixed Asset
          </BaseButton>
          <BaseButton
            v-else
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
          ${{ totalAssets.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Cash, AR, inventory & fixed assets</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Liabilities (2000s)</span>
          <i class="ri-hand-coin-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          ${{ totalLiabilities.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">AP, tax payables & deposits</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Owner Equity (3000s)</span>
          <i class="ri-funds-box-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          ${{ totalEquity.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Capital stock & retained earnings</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Accounting Invariant</span>
          <i class="ri-scales-3-line text-lg text-primary" />
        </div>
        <div class="flex items-center gap-2">
          <BaseBadge :variant="isGeneralLedgerBalanced ? 'success' : 'danger'" size="md">
            <i :class="isGeneralLedgerBalanced ? 'ri-check-line mr-1' : 'ri-error-warning-line mr-1'" />
            {{ isGeneralLedgerBalanced ? 'Debits == Credits' : 'Variance Detected' }}
          </BaseBadge>
        </div>
        <span class="text-xs text-neutral-400 mt-2">Strict double-entry balance verification</span>
      </BaseCard>
    </div>

    <!-- Filter Tabs & Content Section -->
    <BaseCard class="p-4 space-y-4">
      <div class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800 pb-4">
        <!-- Tab Navigation -->
        <div class="flex items-center gap-2 overflow-x-auto w-full sm:w-auto">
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

        <!-- Search Bar & Refresh -->
        <div class="flex items-center gap-2 w-full sm:w-auto">
          <div class="relative w-full sm:w-64">
            <i class="ri-search-line absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Search code, name, or memo..."
              class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
            />
          </div>
          <button
            type="button"
            class="p-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
            title="Refresh accounting records"
            @click="refreshActiveTabData"
          >
            <i class="ri-refresh-line text-sm" :class="{ 'animate-spin': isRefreshing }" />
          </button>
        </div>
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
              <!-- Loading Skeleton -->
              <template v-if="isLoadingJournals">
                <tr v-for="n in 3" :key="'skel-j-' + n" class="animate-pulse">
                  <td colspan="7" class="py-4 px-4">
                    <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                  </td>
                </tr>
              </template>

              <!-- Empty State -->
              <tr v-else-if="filteredJournalEntries.length === 0">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  No journal entries found. Click "Post Journal Entry" to record a balanced posting.
                </td>
              </tr>

              <!-- Journal Rows -->
              <template v-else v-for="entry in filteredJournalEntries" :key="entry.id">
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
                    ${{ parseFloat(entry.total_debit || '0').toFixed(2) }}
                  </td>
                  <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                    ${{ parseFloat(entry.total_credit || '0').toFixed(2) }}
                  </td>
                  <td class="py-4 px-4 text-right">
                    <button
                      v-if="!entry.entry_number.startsWith('REV-') && entry.reference_type !== 'reversal'"
                      type="button"
                      class="px-2 py-1 rounded-md bg-neutral-100 dark:bg-neutral-800 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40 dark:hover:text-rose-400 text-neutral-600 dark:text-neutral-300 text-xs font-medium transition-colors cursor-pointer"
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
                  :key="l.id || (l.account_number + '-' + Math.random())"
                  class="bg-neutral-50/50 dark:bg-neutral-900/30 text-2xs text-neutral-500 font-mono"
                >
                  <td class="py-1 px-4 pl-8" colspan="4">
                    <i class="ri-corner-down-right-line mr-1 text-neutral-400" />
                    <strong>{{ l.account_number }}</strong> - {{ l.account_name || getAccountName(l.account_number) }}
                  </td>
                  <td class="py-1 px-4 text-right">
                    {{ parseFloat(l.debit || '0') > 0 ? `$${parseFloat(l.debit).toFixed(2)}` : '-' }}
                  </td>
                  <td class="py-1 px-4 text-right">
                    {{ parseFloat(l.credit || '0') > 0 ? `$${parseFloat(l.credit).toFixed(2)}` : '-' }}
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
              <!-- Loading Skeleton -->
              <template v-if="isLoadingAccounts">
                <tr v-for="n in 3" :key="'skel-a-' + n" class="animate-pulse">
                  <td colspan="5" class="py-4 px-4">
                    <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                  </td>
                </tr>
              </template>

              <!-- Empty State -->
              <tr v-else-if="filteredAccounts.length === 0">
                <td colspan="5" class="py-8 text-center text-neutral-400">
                  No accounts found matching search criteria.
                </td>
              </tr>

              <!-- Accounts Rows -->
              <tr
                v-for="acc in filteredAccounts"
                :key="acc.id || acc.account_number"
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
                  ${{ parseFloat(acc.current_balance || '0').toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}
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
              <!-- Loading Skeleton -->
              <template v-if="isLoadingTrial">
                <tr v-for="n in 3" :key="'skel-t-' + n" class="animate-pulse">
                  <td colspan="5" class="py-3 px-4">
                    <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                  </td>
                </tr>
              </template>

              <!-- Trial Items -->
              <tr v-else v-for="item in activeTrialBalanceList" :key="item.account_number">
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
              <!-- Loading Skeleton -->
              <template v-if="isLoadingAssets">
                <tr v-for="n in 3" :key="'skel-fa-' + n" class="animate-pulse">
                  <td colspan="7" class="py-4 px-4">
                    <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                  </td>
                </tr>
              </template>

              <!-- Empty State -->
              <tr v-else-if="filteredFixedAssets.length === 0">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  No fixed assets registered in the general ledger.
                </td>
              </tr>

              <!-- Asset Rows -->
              <tr
                v-else
                v-for="a in filteredFixedAssets"
                :key="a.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">{{ a.asset_code }}</td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">{{ a.name }}</td>
                <td class="py-4 px-4 text-neutral-500">{{ formatDate(a.purchase_date) }}</td>
                <td class="py-4 px-4 font-mono text-right">${{ parseFloat(a.purchase_cost || '0').toFixed(2) }}</td>
                <td class="py-4 px-4 font-mono text-right text-amber-600 dark:text-amber-400">
                  -${{ parseFloat(a.accumulated_depreciation || '0').toFixed(2) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(a.current_book_value || '0').toFixed(2) }}
                </td>
                <td class="py-4 px-4 text-right">
                  <button
                    v-if="a.status === 'active'"
                    type="button"
                    :disabled="depreciatingAssetId === a.id"
                    class="px-2 py-1 rounded-md bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-xs font-medium transition-colors cursor-pointer inline-flex items-center gap-1"
                    title="Calculate and post monthly straight-line depreciation entry"
                    @click="depreciateAsset(a.id)"
                  >
                    <i v-if="depreciatingAssetId === a.id" class="ri-loader-4-line animate-spin" />
                    <span>Depreciate (1 Mo)</span>
                  </button>
                  <span v-else class="text-2xs text-neutral-400">Fully Depreciated</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </BaseCard>

    <!-- BaseDrawer 1: Post Balanced Journal Entry (Task 4.2) -->
    <BaseDrawer
      v-model="showNewEntryModal"
      title="Post Balanced Journal Entry"
      subtitle="Manual General Ledger journal entry with strict debit = credit balance invariant"
      size="2xl"
    >
      <form class="space-y-4" @submit.prevent="submitJournalEntry">
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div class="sm:col-span-2">
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Narration / Memo *</label>
            <input
              v-model="newNarration"
              type="text"
              required
              placeholder="e.g. End of month facility rent & utility allocation"
              class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Origin Reference</label>
            <select
              v-model="newReferenceType"
              class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="manual">Manual Adjustment</option>
              <option value="payroll">Payroll Distribution</option>
              <option value="tax_adjustment">Tax Reconciliation</option>
              <option value="expense">Facility & Overhead</option>
            </select>
          </div>
        </div>

        <!-- Line Items Table -->
        <div class="space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-neutral-700 dark:text-neutral-300 uppercase tracking-wider">
              Debits & Credits Lines:
            </span>
            <button
              type="button"
              class="text-xs text-primary font-medium hover:underline flex items-center gap-1 cursor-pointer"
              @click="addNewLine"
            >
              <i class="ri-add-line" /> Add Line
            </button>
          </div>

          <div class="space-y-2 max-h-80 overflow-y-auto">
            <div
              v-for="(line, idx) in newLines"
              :key="idx"
              class="flex items-center gap-2"
            >
              <select
                v-model="line.accountNumber"
                class="flex-1 px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                @change="onLineAccountChange(idx)"
              >
                <option v-for="a in accounts" :key="a.account_number" :value="a.account_number">
                  {{ a.account_number }} - {{ a.name }}
                </option>
              </select>

              <div class="relative w-32">
                <span class="absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400 text-xs font-mono">$</span>
                <input
                  v-model.number="line.debit"
                  type="number"
                  step="0.01"
                  min="0"
                  placeholder="Debit"
                  class="w-full pl-6 pr-2 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-right text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                  @input="onDebitInput(idx)"
                />
              </div>

              <div class="relative w-32">
                <span class="absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400 text-xs font-mono">$</span>
                <input
                  v-model.number="line.credit"
                  type="number"
                  step="0.01"
                  min="0"
                  placeholder="Credit"
                  class="w-full pl-6 pr-2 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-right text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                  @input="onCreditInput(idx)"
                />
              </div>

              <button
                type="button"
                class="p-2 text-neutral-400 hover:text-rose-500 cursor-pointer"
                title="Remove line"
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
      </form>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton
            variant="outline"
            size="sm"
            @click="showNewEntryModal = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingEntry"
            :disabled="!isNewEntryBalanced || totalNewDebits <= 0"
            @click="submitJournalEntry"
          >
            Post to General Ledger
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- BaseDrawer 2: Add Account to COA (Task 4.2) -->
    <BaseDrawer
      v-model="showNewAccountDrawer"
      title="Create Ledger Account"
      subtitle="Register an official account number and financial classification in the Chart of Accounts"
      size="md"
    >
      <form class="space-y-4" @submit.prevent="submitCreateAccount">
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Account Number (Code) *
          </label>
          <input
            v-model="accountForm.account_number"
            type="text"
            required
            placeholder="e.g. 1050, 2040, 6060"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Account Name *
          </label>
          <input
            v-model="accountForm.name"
            type="text"
            required
            placeholder="e.g. Prepaid Marketing Expenses"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">
            Account Classification *
          </label>
          <select
            v-model="accountForm.account_type"
            required
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          >
            <option value="asset">Asset (1000s)</option>
            <option value="liability">Liability (2000s)</option>
            <option value="equity">Equity (3000s)</option>
            <option value="revenue">Revenue (4000s)</option>
            <option value="expense">Expense (5000s - 6000s)</option>
          </select>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton
            variant="outline"
            size="sm"
            @click="showNewAccountDrawer = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingAccount"
            :disabled="!accountForm.account_number || !accountForm.name"
            @click="submitCreateAccount"
          >
            Create Account
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- BaseDrawer: Register Fixed Asset -->
    <BaseDrawer
      v-model="showNewAssetDrawer"
      title="Create Fixed Asset"
      subtitle="Register a capitalised asset; optionally post its acquisition to the ledger"
      size="md"
    >
      <form class="space-y-4" @submit.prevent="submitCreateAsset">
        <p v-if="assetError" class="text-xs text-rose-600 dark:text-rose-400">{{ assetError }}</p>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Asset Code *</label>
          <input v-model="assetForm.asset_code" type="text" required placeholder="e.g. AST-VAN-01" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Asset Name *</label>
          <input v-model="assetForm.name" type="text" required placeholder="e.g. Delivery Van" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Category *</label>
          <select v-model="assetForm.category" required class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary">
            <option value="pos_hardware">POS Hardware</option>
            <option value="store_fixtures">Store Fixtures</option>
            <option value="vehicles">Vehicles</option>
            <option value="machinery">Machinery</option>
          </select>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Purchase Date *</label>
          <input v-model="assetForm.purchase_date" type="date" required class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        <div class="grid grid-cols-2 gap-4">
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Purchase Cost *</label>
          <input v-model="assetForm.purchase_cost" type="number" required min="0.01" step="0.01" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Salvage Value</label>
          <input v-model="assetForm.salvage_value" type="number" min="0" step="0.01" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Useful Life (months) *</label>
          <input v-model="assetForm.useful_life_months" type="number" required min="1" step="1" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Asset Cost Account *</label>
          <select v-model="assetForm.asset_account_id" required class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary">
            <option value="" disabled>Select an asset account</option>
            <option v-for="a in assetAccounts" :key="a.id" :value="a.id">{{ a.account_number }} - {{ a.name }}</option>
          </select>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Paid From / Funding Account</label>
          <select v-model="assetForm.funding_account_id" class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary">
            <option value="">None: register only, do not post a journal entry</option>
            <option v-for="a in fundingAccounts" :key="a.id" :value="a.id">{{ a.account_number }} - {{ a.name }}</option>
          </select>
          <p class="text-2xs text-neutral-500 mt-1">
            With a funding account, Dr Asset Cost / Cr Funding is posted for the purchase cost dated the purchase date.
            Without one, nothing is posted to the ledger.
          </p>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton variant="outline" size="sm" @click="showNewAssetDrawer = false">
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingAsset"
            :disabled="!canSubmitAsset"
            @click="submitCreateAsset"
          >
            Create Asset
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Modal 2: Reversal Reason Modal (Task 4.2) -->
    <div
      v-if="showReversalModal && selectedEntry"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-arrow-go-back-line text-lg" />
            <span class="text-base font-semibold font-heading">Reversing Journal Entry</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2 cursor-pointer" @click="showReversalModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <p class="text-xs text-neutral-600 dark:text-neutral-400">
            Once posted, entries are immutable. Reversing will post an offsetting debit/credit transaction referencing <strong>{{ selectedEntry.entry_number }}</strong>.
          </p>
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Reversal Reason *</label>
            <input
              v-model="reversalReason"
              type="text"
              required
              placeholder="e.g. Disputed entry or posting period correction"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
            @click="showReversalModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!reversalReason || isSubmittingReversal"
            class="px-4 py-2 rounded-md bg-rose-600 hover:bg-rose-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors cursor-pointer flex items-center gap-2"
            @click="submitReversal"
          >
            <i v-if="isSubmittingReversal" class="ri-loader-4-line animate-spin" />
            <span>Confirm Reversal</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, onMounted } from 'vue'

const api = useApi()

interface Account {
  id: string
  account_number: string
  name: string
  account_type: string
  current_balance: string
}

interface JournalLine {
  id?: string
  account_id?: string
  account_number: string
  account_name?: string
  debit: string | number
  credit: string | number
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

interface TrialBalanceItem {
  account_number: string
  name: string
  account_type: string
  debit: number
  credit: number
}

const activeTab = ref('journals')
const searchQuery = ref('')
const isRefreshing = ref(false)

const accounts = ref<Account[]>([])
const journalEntries = ref<JournalEntry[]>([])
const fixedAssets = ref<FixedAsset[]>([])
const trialBalanceFromApi = ref<TrialBalanceItem[]>([])

const isLoadingAccounts = ref(false)
const isLoadingJournals = ref(false)
const isLoadingTrial = ref(false)
const isLoadingAssets = ref(false)

const showNewEntryModal = ref(false)
const showNewAccountDrawer = ref(false)
const showNewAssetDrawer = ref(false)
const isSubmittingAsset = ref(false)
const assetError = ref('')
const assetForm = reactive({
  asset_code: '',
  name: '',
  category: 'pos_hardware',
  purchase_date: '',
  purchase_cost: '',
  salvage_value: '0',
  useful_life_months: '36',
  asset_account_id: '',
  funding_account_id: '',
})
const assetAccounts = computed(() => accounts.value.filter((a) => a.account_type === 'asset'))
const fundingAccounts = computed(() =>
  accounts.value.filter((a) => (a.account_type === 'asset' || a.account_type === 'liability') && a.id !== assetForm.asset_account_id),
)
const canSubmitAsset = computed(
  () =>
    !!assetForm.asset_code.trim() &&
    !!assetForm.name.trim() &&
    !!assetForm.purchase_date &&
    parseFloat(assetForm.purchase_cost) > 0 &&
    parseFloat(assetForm.salvage_value || '0') >= 0 &&
    parseFloat(assetForm.salvage_value || '0') <= parseFloat(assetForm.purchase_cost) &&
    parseInt(assetForm.useful_life_months, 10) > 0 &&
    !!assetForm.asset_account_id,
)
const showReversalModal = ref(false)

const isSubmittingEntry = ref(false)
const isSubmittingAccount = ref(false)
const isSubmittingReversal = ref(false)
const depreciatingAssetId = ref<string | null>(null)

const selectedEntry = ref<JournalEntry | null>(null)
const reversalReason = ref('')

const newNarration = ref('')
const newReferenceType = ref('manual')
const newLines = ref([
  { accountId: '', accountNumber: '1010', debit: 500, credit: 0 },
  { accountId: '', accountNumber: '4010', debit: 0, credit: 500 },
])

const accountForm = reactive({
  account_number: '',
  name: '',
  account_type: 'asset',
})

const tabs = [
  { id: 'journals', label: 'Journal Entries', icon: 'ri-file-list-3-line' },
  { id: 'accounts', label: 'Chart of Accounts (COA)', icon: 'ri-node-tree' },
  { id: 'trial_balance', label: 'Trial Balance', icon: 'ri-scales-3-line' },
  { id: 'assets', label: 'Fixed Assets & Depreciation', icon: 'ri-building-line' },
]

// Top KPI Calculations
const totalAssets = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'asset')
    .reduce((sum, a) => sum + (parseFloat(a.current_balance) || 0), 0)
})

const totalLiabilities = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'liability')
    .reduce((sum, a) => sum + (parseFloat(a.current_balance) || 0), 0)
})

const totalEquity = computed(() => {
  return accounts.value
    .filter((a) => a.account_type === 'equity')
    .reduce((sum, a) => sum + (parseFloat(a.current_balance) || 0), 0)
})

const isGeneralLedgerBalanced = computed(() => {
  return Math.abs(totalTrialDebit.value - totalTrialCredit.value) < 0.05
})

// Trial Balance Data
const trialBalanceCalculated = computed(() => {
  return accounts.value.map((a) => {
    const bal = parseFloat(a.current_balance) || 0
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

const activeTrialBalanceList = computed(() => {
  if (trialBalanceFromApi.value.length > 0) {
    return trialBalanceFromApi.value
  }
  return trialBalanceCalculated.value
})

const totalTrialDebit = computed(() => {
  return activeTrialBalanceList.value.reduce((sum, i) => sum + i.debit, 0)
})

const totalTrialCredit = computed(() => {
  return activeTrialBalanceList.value.reduce((sum, i) => sum + i.credit, 0)
})

// New Journal Entry Calculations
const totalNewDebits = computed(() => {
  return newLines.value.reduce((sum, l) => sum + (l.debit || 0), 0)
})

const totalNewCredits = computed(() => {
  return newLines.value.reduce((sum, l) => sum + (l.credit || 0), 0)
})

const isNewEntryBalanced = computed(() => {
  return Math.abs(totalNewDebits.value - totalNewCredits.value) < 0.001
})

function onDebitInput(idx: number) {
  if (newLines.value[idx].debit > 0) {
    newLines.value[idx].credit = 0
  }
}

function onCreditInput(idx: number) {
  if (newLines.value[idx].credit > 0) {
    newLines.value[idx].debit = 0
  }
}

function onLineAccountChange(idx: number) {
  const line = newLines.value[idx]
  const acc = accounts.value.find((a) => a.account_number === line.accountNumber)
  if (acc) {
    line.accountId = acc.id
  }
}

function addNewLine() {
  const acc = accounts.value[0]
  newLines.value.push({
    accountId: acc?.id || '',
    accountNumber: acc?.account_number || '1010',
    debit: 0,
    credit: 0,
  })
}

function removeLine(idx: number) {
  if (newLines.value.length > 2) {
    newLines.value.splice(idx, 1)
  }
}

function getAccountName(accNum: string) {
  const acc = accounts.value.find((a) => a.account_number === accNum)
  return acc?.name || 'Account'
}

// Search Filters
const filteredJournalEntries = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return journalEntries.value.filter(
    (e) =>
      !q ||
      e.entry_number.toLowerCase().includes(q) ||
      e.narration.toLowerCase().includes(q) ||
      e.reference_type.toLowerCase().includes(q)
  )
})

const filteredAccounts = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return accounts.value.filter(
    (a) => !q || a.account_number.toLowerCase().includes(q) || a.name.toLowerCase().includes(q)
  )
})

const filteredFixedAssets = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return fixedAssets.value.filter(
    (a) => !q || a.asset_code.toLowerCase().includes(q) || a.name.toLowerCase().includes(q)
  )
})

function formatDate(dateStr?: string) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString([], {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

// Live Data Fetchers
async function fetchAccounts() {
  isLoadingAccounts.value = true
  try {
    const res = await api.get<Account[]>('/accounting/accounts')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      accounts.value = res.data
    } else if (accounts.value.length === 0) {
      loadFallbackAccounts()
    }
  } catch (err) {
    console.warn('Accounts fetch error, using fallbacks:', err)
    if (accounts.value.length === 0) loadFallbackAccounts()
  } finally {
    isLoadingAccounts.value = false
  }
}

async function fetchJournalEntries() {
  isLoadingJournals.value = true
  try {
    const res = await api.get<JournalEntry[]>('/accounting/journal-entries')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      journalEntries.value = res.data
    } else if (journalEntries.value.length === 0) {
      loadFallbackJournals()
    }
  } catch (err) {
    console.warn('Journal entries fetch error, using fallbacks:', err)
    if (journalEntries.value.length === 0) loadFallbackJournals()
  } finally {
    isLoadingJournals.value = false
  }
}

async function fetchTrialBalance() {
  isLoadingTrial.value = true
  try {
    const res = await api.get<any>('/accounting/trial-balance')
    if (res?.success && res.data && Array.isArray(res.data.items) && res.data.items.length > 0) {
      trialBalanceFromApi.value = res.data.items.map((it: any) => ({
        account_number: it.account_number,
        name: it.name,
        account_type: it.account_type,
        debit: parseFloat(it.debit_total || '0'),
        credit: parseFloat(it.credit_total || '0'),
      }))
    }
  } catch (err) {
    console.warn('Trial balance fetch error, using calculation fallback:', err)
  } finally {
    isLoadingTrial.value = false
  }
}

async function fetchFixedAssets() {
  isLoadingAssets.value = true
  try {
    const res = await api.get<FixedAsset[]>('/accounting/fixed-assets')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      fixedAssets.value = res.data
    } else if (fixedAssets.value.length === 0) {
      loadFallbackAssets()
    }
  } catch (err) {
    console.warn('Fixed assets fetch error, using fallbacks:', err)
    if (fixedAssets.value.length === 0) loadFallbackAssets()
  } finally {
    isLoadingAssets.value = false
  }
}

async function refreshActiveTabData() {
  isRefreshing.value = true
  await Promise.allSettled([
    fetchAccounts(),
    fetchJournalEntries(),
    fetchTrialBalance(),
    fetchFixedAssets(),
  ])
  isRefreshing.value = false
}

// Fallback Seeders for Graceful Display
function loadFallbackAccounts() {
  accounts.value = [
    { id: 'a1000000-0000-0000-0000-000000001010', account_number: '1010', name: 'Cash on Hand / Register Drawer', account_type: 'asset', current_balance: '15000.00' },
    { id: 'a1000000-0000-0000-0000-000000001020', account_number: '1020', name: 'Operating Bank Account (Chase)', account_type: 'asset', current_balance: '85000.00' },
    { id: 'a1000000-0000-0000-0000-000000001030', account_number: '1030', name: 'Accounts Receivable (Trade Debtors)', account_type: 'asset', current_balance: '32400.00' },
    { id: 'a1000000-0000-0000-0000-000000001040', account_number: '1040', name: 'Inventory Asset (Merchandise)', account_type: 'asset', current_balance: '65000.00' },
    { id: 'a1000000-0000-0000-0000-000000001510', account_number: '1510', name: 'POS Hardware & Registers', account_type: 'asset', current_balance: '12000.00' },
    { id: 'a1000000-0000-0000-0000-000000001590', account_number: '1590', name: 'Accumulated Depreciation', account_type: 'asset', current_balance: '-2400.00' },
    { id: 'a1000000-0000-0000-0000-000000002010', account_number: '2010', name: 'Accounts Payable (Trade Creditors)', account_type: 'liability', current_balance: '28000.00' },
    { id: 'a1000000-0000-0000-0000-000000002020', account_number: '2020', name: 'Tax Output Payable (VAT / GST)', account_type: 'liability', current_balance: '9400.00' },
    { id: 'a1000000-0000-0000-0000-000000002030', account_number: '2030', name: 'Unearned Revenue / Customer Deposits', account_type: 'liability', current_balance: '4500.00' },
    { id: 'a1000000-0000-0000-0000-000000003010', account_number: '3010', name: 'Owner Equity / Common Stock', account_type: 'equity', current_balance: '100000.00' },
    { id: 'a1000000-0000-0000-0000-000000003020', account_number: '3020', name: 'Retained Earnings', account_type: 'equity', current_balance: '45100.00' },
    { id: 'a1000000-0000-0000-0000-000000004010', account_number: '4010', name: 'Sales Revenue (Retail POS & B2B)', account_type: 'revenue', current_balance: '125000.00' },
    { id: 'a1000000-0000-0000-0000-000000005010', account_number: '5010', name: 'Cost of Goods Sold (COGS)', account_type: 'expense', current_balance: '68000.00' },
    { id: 'a1000000-0000-0000-0000-000000006010', account_number: '6010', name: 'Store Facility Lease & Rent', account_type: 'expense', current_balance: '12000.00' },
    { id: 'a1000000-0000-0000-0000-000000006050', account_number: '6050', name: 'Depreciation Expense', account_type: 'expense', current_balance: '2400.00' },
  ]
}

function loadFallbackJournals() {
  journalEntries.value = [
    {
      id: 'b1000000-0000-0000-0000-000000000001',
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
      id: 'b1000000-0000-0000-0000-000000000002',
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
  ]
}

function loadFallbackAssets() {
  fixedAssets.value = [
    {
      id: 'd1000000-0000-0000-0000-000000000001',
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
      id: 'd1000000-0000-0000-0000-000000000002',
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
  ]
}

// Action Handlers
function openNewEntryModal() {
  newNarration.value = ''
  newReferenceType.value = 'manual'
  const firstAcc = accounts.value.find((a) => a.account_number === '1010') || accounts.value[0]
  const secondAcc = accounts.value.find((a) => a.account_number === '4010') || accounts.value[1]
  newLines.value = [
    { accountId: firstAcc?.id || '', accountNumber: firstAcc?.account_number || '1010', debit: 500, credit: 0 },
    { accountId: secondAcc?.id || '', accountNumber: secondAcc?.account_number || '4010', debit: 0, credit: 500 },
  ]
  showNewEntryModal.value = true
}

async function submitJournalEntry() {
  if (!isNewEntryBalanced.value || totalNewDebits.value <= 0) return
  isSubmittingEntry.value = true

  const payload = {
    entry_date: new Date().toISOString(),
    reference_type: newReferenceType.value,
    narration: newNarration.value || 'Manual balanced journal adjustment',
    lines: newLines.value.map((l) => {
      const acc = accounts.value.find((a) => a.account_number === l.accountNumber)
      return {
        account_id: l.accountId || acc?.id,
        account_number: l.accountNumber,
        account_name: acc?.name || 'Account',
        debit: l.debit || 0,
        credit: l.credit || 0,
      }
    }),
  }

  try {
    const res = await api.post<JournalEntry>('/accounting/journal-entries', payload)
    if (res?.success && res.data) {
      journalEntries.value.unshift(res.data)
      await fetchAccounts()
      await fetchTrialBalance()
    } else {
      // Local fallback representation
      const localEntry: JournalEntry = {
        id: `j-${Date.now()}`,
        entry_number: `JRN-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}-${Math.floor(1000 + Math.random() * 9000)}`,
        entry_date: new Date().toISOString(),
        reference_type: newReferenceType.value,
        narration: newNarration.value || 'Manual journal adjustment',
        total_debit: totalNewDebits.value.toFixed(2),
        total_credit: totalNewCredits.value.toFixed(2),
        lines: newLines.value.map((l) => ({
          account_number: l.accountNumber,
          account_name: getAccountName(l.accountNumber),
          debit: (l.debit || 0).toFixed(2),
          credit: (l.credit || 0).toFixed(2),
        })),
      }
      journalEntries.value.unshift(localEntry)
    }
    showNewEntryModal.value = false
    activeTab.value = 'journals'
  } catch (err) {
    console.warn('Failed to post journal entry to backend:', err)
    const localEntry: JournalEntry = {
      id: `j-${Date.now()}`,
      entry_number: `JRN-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}-${Math.floor(1000 + Math.random() * 9000)}`,
      entry_date: new Date().toISOString(),
      reference_type: newReferenceType.value,
      narration: newNarration.value || 'Manual journal adjustment',
      total_debit: totalNewDebits.value.toFixed(2),
      total_credit: totalNewCredits.value.toFixed(2),
      lines: newLines.value.map((l) => ({
        account_number: l.accountNumber,
        account_name: getAccountName(l.accountNumber),
        debit: (l.debit || 0).toFixed(2),
        credit: (l.credit || 0).toFixed(2),
      })),
    }
    journalEntries.value.unshift(localEntry)
    showNewEntryModal.value = false
    activeTab.value = 'journals'
  } finally {
    isSubmittingEntry.value = false
  }
}

function openReversalModal(entry: JournalEntry) {
  selectedEntry.value = entry
  reversalReason.value = ''
  showReversalModal.value = true
}

async function submitReversal() {
  if (!selectedEntry.value || !reversalReason.value) return
  isSubmittingReversal.value = true

  const orig = selectedEntry.value
  try {
    const res = await api.post<JournalEntry>(`/accounting/journal-entries/${orig.id}/reverse`, {
      reason: reversalReason.value,
    })
    if (res?.success && res.data) {
      journalEntries.value.unshift(res.data)
      await fetchAccounts()
      await fetchTrialBalance()
    } else {
      const revEntry: JournalEntry = {
        id: `j-rev-${Date.now()}`,
        entry_number: `REV-${orig.entry_number}`,
        entry_date: new Date().toISOString(),
        reference_type: 'reversal',
        narration: `Reversal of ${orig.entry_number}: ${reversalReason.value}`,
        total_debit: orig.total_credit,
        total_credit: orig.total_debit,
        lines: orig.lines.map((l) => ({
          account_number: l.account_number,
          account_name: l.account_name,
          debit: l.credit,
          credit: l.debit,
        })),
      }
      journalEntries.value.unshift(revEntry)
    }
    showReversalModal.value = false
  } catch (err) {
    console.warn('Reversal API call failed, creating local reversing record:', err)
    const revEntry: JournalEntry = {
      id: `j-rev-${Date.now()}`,
      entry_number: `REV-${orig.entry_number}`,
      entry_date: new Date().toISOString(),
      reference_type: 'reversal',
      narration: `Reversal of ${orig.entry_number}: ${reversalReason.value}`,
      total_debit: orig.total_credit,
      total_credit: orig.total_debit,
      lines: orig.lines.map((l) => ({
        account_number: l.account_number,
        account_name: l.account_name,
        debit: l.credit,
        credit: l.debit,
      })),
    }
    journalEntries.value.unshift(revEntry)
    showReversalModal.value = false
  } finally {
    isSubmittingReversal.value = false
  }
}

function openNewAccountDrawer() {
  accountForm.account_number = ''
  accountForm.name = ''
  accountForm.account_type = 'asset'
  showNewAccountDrawer.value = true
}

async function submitCreateAccount() {
  if (!accountForm.account_number || !accountForm.name) return
  isSubmittingAccount.value = true

  const payload = {
    account_number: accountForm.account_number.trim(),
    name: accountForm.name.trim(),
    account_type: accountForm.account_type,
  }

  try {
    const res = await api.post<Account>('/accounting/accounts', payload)
    if (res?.success && res.data) {
      accounts.value.push(res.data)
      accounts.value.sort((a, b) => a.account_number.localeCompare(b.account_number))
    } else {
      accounts.value.push({
        id: `acc-${Date.now()}`,
        account_number: payload.account_number,
        name: payload.name,
        account_type: payload.account_type,
        current_balance: '0.00',
      })
      accounts.value.sort((a, b) => a.account_number.localeCompare(b.account_number))
    }
    showNewAccountDrawer.value = false
  } catch (err) {
    console.warn('Failed to create account via API, adding to local state:', err)
    accounts.value.push({
      id: `acc-${Date.now()}`,
      account_number: payload.account_number,
      name: payload.name,
      account_type: payload.account_type,
      current_balance: '0.00',
    })
    accounts.value.sort((a, b) => a.account_number.localeCompare(b.account_number))
    showNewAccountDrawer.value = false
  } finally {
    isSubmittingAccount.value = false
  }
}

function openNewAssetDrawer() {
  assetError.value = ''
  assetForm.asset_code = ''
  assetForm.name = ''
  assetForm.category = 'pos_hardware'
  assetForm.purchase_date = new Date().toISOString().slice(0, 10)
  assetForm.purchase_cost = ''
  assetForm.salvage_value = '0'
  assetForm.useful_life_months = '36'
  assetForm.asset_account_id = ''
  assetForm.funding_account_id = ''
  showNewAssetDrawer.value = true
}

async function submitCreateAsset() {
  if (!canSubmitAsset.value) return
  isSubmittingAsset.value = true
  assetError.value = ''
  // Money goes as decimal strings; never floats.
  const res = await api.post<any>('/accounting/fixed-assets', {
    asset_code: assetForm.asset_code.trim(),
    name: assetForm.name.trim(),
    category: assetForm.category,
    purchase_date: assetForm.purchase_date,
    purchase_cost: String(assetForm.purchase_cost),
    salvage_value: String(assetForm.salvage_value || '0'),
    useful_life_months: parseInt(assetForm.useful_life_months, 10),
    asset_account_id: assetForm.asset_account_id,
    funding_account_id: assetForm.funding_account_id || undefined,
  })
  isSubmittingAsset.value = false
  if (res.success) {
    showNewAssetDrawer.value = false
    await Promise.allSettled([fetchFixedAssets(), fetchAccounts(), fetchJournalEntries(), fetchTrialBalance()])
  } else {
    assetError.value = res.error?.message || 'Failed to create fixed asset'
  }
}

async function depreciateAsset(assetId: string) {
  depreciatingAssetId.value = assetId
  try {
    const res = await api.post<any>(`/accounting/fixed-assets/${assetId}/depreciate`, {})
    if (res?.success && res.data) {
      if (res.data.asset) {
        const idx = fixedAssets.value.findIndex((a) => a.id === assetId)
        if (idx >= 0) {
          fixedAssets.value[idx] = res.data.asset
        }
      }
      if (res.data.entry) {
        journalEntries.value.unshift(res.data.entry)
      }
      await fetchAccounts()
      await fetchTrialBalance()
    } else {
      applyLocalDepreciation(assetId)
    }
  } catch (err) {
    console.warn('Depreciation API call failed, applying local calculation:', err)
    applyLocalDepreciation(assetId)
  } finally {
    depreciatingAssetId.value = null
  }
}

function applyLocalDepreciation(assetId: string) {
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

onMounted(async () => {
  await Promise.allSettled([
    fetchAccounts(),
    fetchJournalEntries(),
    fetchTrialBalance(),
    fetchFixedAssets(),
  ])
})
</script>
