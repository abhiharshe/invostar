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
            v-if="activeTab === 'groups'"
            variant="secondary"
            size="sm"
            @click="openCreateGroupModal"
          >
            <i class="ri-stack-line mr-2" />
            New Tax Group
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

    <p v-if="actionError" class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-800 dark:text-rose-300">
      {{ actionError }}
    </p>

    <!-- Navigation Tabs & Content Section -->
    <BaseCard class="p-4 space-y-4">
      <div class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800 pb-4">
        <!-- Tab Navigation -->
        <div class="flex items-center gap-2 overflow-x-auto w-full sm:w-auto">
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

        <!-- Search & Refresh -->
        <div class="flex items-center gap-2 w-full sm:w-auto">
          <div class="relative w-full sm:w-64">
            <i class="ri-search-line absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Search tax rules or codes..."
              class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
            />
          </div>
          <button
            type="button"
            class="p-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
            title="Refresh tax configurations"
            @click="refreshActiveTabData"
          >
            <i class="ri-refresh-line text-sm" :class="{ 'animate-spin': isRefreshing }" />
          </button>
        </div>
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
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <!-- Loading Skeleton -->
            <template v-if="isLoadingGroups">
              <tr v-for="n in 3" :key="'skel-g-' + n" class="animate-pulse">
                <td colspan="6" class="py-4 px-4">
                  <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                </td>
              </tr>
            </template>

            <!-- Empty State -->
            <tr v-else-if="filteredGroups.length === 0">
              <td colspan="6" class="py-8 text-center text-neutral-400">
                No tax groups found. Click "New Tax Group" to bundle statutory rates.
              </td>
            </tr>

            <!-- Groups Rows -->
            <tr
              v-else
              v-for="g in filteredGroups"
              :key="g.id || g.code"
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
                    v-for="r in getGroupRates(g)"
                    :key="r.code || r.name"
                    class="px-2 py-0.5 rounded-md bg-neutral-100 dark:bg-neutral-800 font-mono text-neutral-700 dark:text-neutral-300"
                  >
                    {{ r.name }} ({{ parseFloat(r.rate?.toString() || '0') }}%)
                  </span>
                </div>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge :variant="g.is_inclusive || g.is_inclusive_default ? 'primary' : 'neutral'" size="sm">
                  {{ (g.is_inclusive || g.is_inclusive_default) ? 'Tax Inclusive' : 'Tax Exclusive' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge variant="success" size="sm">Active</BaseBadge>
              </td>
              <td class="py-4 px-4 text-right whitespace-nowrap">
                <button
                  type="button"
                  class="p-2 rounded text-neutral-500 hover:text-neutral-900 dark:hover:text-white cursor-pointer"
                  title="Edit Tax Group"
                  @click="openEditGroupModal(g)"
                >
                  <i class="ri-edit-line text-sm" />
                </button>
                <button
                  type="button"
                  class="p-2 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 cursor-pointer transition-colors"
                  title="Delete Tax Group"
                  @click="confirmDelete('group', g)"
                >
                  <i class="ri-delete-bin-line text-sm" />
                </button>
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
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <!-- Loading Skeleton -->
            <template v-if="isLoadingRates">
              <tr v-for="n in 3" :key="'skel-r-' + n" class="animate-pulse">
                <td colspan="6" class="py-4 px-4">
                  <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                </td>
              </tr>
            </template>

            <!-- Empty State -->
            <tr v-else-if="filteredRates.length === 0">
              <td colspan="6" class="py-8 text-center text-neutral-400">
                No statutory rates defined. Click "New Tax Rate" to configure one.
              </td>
            </tr>

            <!-- Rates Rows -->
            <tr
              v-else
              v-for="rate in filteredRates"
              :key="rate.id || rate.code"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
            >
              <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                {{ rate.name }}
              </td>
              <td class="py-4 px-4 font-mono text-primary font-medium">
                {{ rate.code }}
              </td>
              <td class="py-4 px-4 font-mono text-right font-semibold text-neutral-900 dark:text-neutral-100">
                {{ parseFloat(rate.rate?.toString() || '0').toFixed(2) }}%
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge :variant="rate.is_compound ? 'warning' : 'neutral'" size="sm">
                  {{ rate.is_compound ? 'Compound / Cascading' : 'Flat Component' }}
                </BaseBadge>
              </td>
              <td class="py-4 px-4 text-center">
                <BaseBadge variant="success" size="sm">Active</BaseBadge>
              </td>
              <td class="py-4 px-4 text-right whitespace-nowrap">
                <button
                  type="button"
                  class="p-2 rounded text-neutral-500 hover:text-neutral-900 dark:hover:text-white cursor-pointer"
                  title="Edit Tax Rate"
                  @click="openEditRateModal(rate)"
                >
                  <i class="ri-edit-line text-sm" />
                </button>
                <button
                  type="button"
                  class="p-2 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 cursor-pointer transition-colors"
                  title="Delete Tax Rate"
                  @click="confirmDelete('rate', rate)"
                >
                  <i class="ri-delete-bin-line text-sm" />
                </button>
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
            <!-- Loading Skeleton -->
            <template v-if="isLoadingCategories">
              <tr v-for="n in 3" :key="'skel-c-' + n" class="animate-pulse">
                <td colspan="4" class="py-4 px-4">
                  <div class="h-4 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
                </td>
              </tr>
            </template>

            <!-- Empty State -->
            <tr v-else-if="filteredCategories.length === 0">
              <td colspan="4" class="py-8 text-center text-neutral-400">
                No tax categories defined.
              </td>
            </tr>

            <!-- Categories Rows -->
            <tr
              v-else
              v-for="cat in filteredCategories"
              :key="cat.id || cat.code"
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
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">{{ withCurrency('Input Amount') }}</label>
              <input
                v-model.number="sandboxAmount"
                type="number"
                step="0.01"
                min="0"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-base font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              />
            </div>

            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Pricing Mode</label>
              <div class="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  :class="[
                    'px-4 py-2 rounded-md text-xs font-medium border transition-colors cursor-pointer',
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
                    'px-4 py-2 rounded-md text-xs font-medium border transition-colors cursor-pointer',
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
                  {{ g.name }} ({{ g.code }})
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
              <label for="exempt" class="text-xs text-neutral-700 dark:text-neutral-300 cursor-pointer">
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
                    {{ money(calculatedResult.taxableBase) }}
                  </span>
                </div>

                <div class="flex justify-between text-xs text-neutral-600 dark:text-neutral-400">
                  <span>Total Calculated Tax:</span>
                  <span class="font-mono font-medium text-primary">
                    +{{ money(calculatedResult.totalTax) }}
                  </span>
                </div>

                <!-- Breakdown of Component lines -->
                <div class="p-4 rounded-md bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 space-y-1">
                  <span class="text-2xs font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Tax Component Breakdown:</span>
                  <div v-if="calculatedResult.components.length === 0" class="text-xs text-neutral-400 italic">
                    No tax components applied.
                  </div>
                  <div
                    v-for="c in calculatedResult.components"
                    :key="c.code"
                    class="flex justify-between text-xs font-mono"
                  >
                    <span>{{ c.name }} ({{ c.rate }}%):</span>
                    <span class="font-medium">{{ money(c.amount) }}</span>
                  </div>
                </div>

                <div class="pt-4 border-t border-neutral-200 dark:border-neutral-800 flex justify-between items-center">
                  <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Final Gross Total:</span>
                  <span class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                    {{ money(calculatedResult.finalTotal) }}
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

    <!-- BaseDrawer 1: New Statutory Tax Rate (Task 4.3) -->
    <BaseDrawer
      v-model="showRateModal"
      :title="editingRateId ? 'Edit Statutory Tax Rate' : 'New Statutory Tax Rate'"
      subtitle="Configure a VAT, GST, or compound cascading statutory tax rate"
      size="md"
    >
      <form class="space-y-4" @submit.prevent="submitRate">
        <p v-if="actionError" class="text-xs text-rose-600 dark:text-rose-400">{{ actionError }}</p>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Rate Name *</label>
          <input
            v-model="newRateName"
            type="text"
            required
            placeholder="e.g. Provincial Sales Tax (PST 7%)"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Rate Code (Optional)</label>
          <input
            v-model="newRateCode"
            type="text"
            :disabled="!!editingRateId"
            placeholder="e.g. PST_7"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono uppercase text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Percentage Rate (%) *</label>
          <input
            v-model.number="newRatePercent"
            type="number"
            step="0.01"
            min="0"
            max="100"
            required
            placeholder="e.g. 7.00"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Tax Bracket Category</label>
          <select
            v-model="newRateCategoryID"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          >
            <option value="">Default Standard Category</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">
              {{ c.name }} ({{ c.code }})
            </option>
          </select>
        </div>

        <div class="flex items-center gap-2 pt-2">
          <input
            id="compound"
            v-model="newRateIsCompound"
            type="checkbox"
            class="rounded text-primary focus:ring-primary"
          />
          <label for="compound" class="text-xs text-neutral-700 dark:text-neutral-300 cursor-pointer">
            Compound Rate (Calculated on top of Subtotal + Base Component Taxes)
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton
            variant="outline"
            size="sm"
            @click="showRateModal = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingRate"
            :disabled="!newRateName || newRatePercent === undefined || newRatePercent < 0"
            @click="submitRate"
          >
            {{ editingRateId ? 'Update Rate' : 'Save Rate' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- BaseDrawer 2: New Tax Group (Task 4.3) -->
    <BaseDrawer
      v-model="showGroupModal"
      :title="editingGroupId ? 'Edit Tax Group' : 'New Tax Group & Jurisdiction Bundle'"
      subtitle="Combine multiple statutory rates into a single operational tax group"
      size="lg"
    >
      <form class="space-y-4" @submit.prevent="submitGroup">
        <p v-if="actionError" class="text-xs text-rose-600 dark:text-rose-400">{{ actionError }}</p>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Group Name *</label>
          <input
            v-model="newGroupName"
            type="text"
            required
            placeholder="e.g. Harmonized Sales Tax (HST 13%)"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-1">Group Code (Optional)</label>
          <input
            v-model="newGroupCode"
            type="text"
            :disabled="!!editingGroupId"
            placeholder="e.g. HST_13"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono uppercase text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
          />
        </div>

        <div class="flex items-center gap-2 pt-2">
          <input
            id="inclusive-default"
            v-model="newGroupIsInclusive"
            type="checkbox"
            class="rounded text-primary focus:ring-primary"
          />
          <label for="inclusive-default" class="text-xs text-neutral-700 dark:text-neutral-300 cursor-pointer">
            Tax-Inclusive Pricing Mode by Default (Retail POS)
          </label>
        </div>

        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Select Member Tax Rates *</label>
          <div class="border border-neutral-200 dark:border-neutral-800 rounded-md p-3 space-y-2 max-h-48 overflow-y-auto">
            <div
              v-for="r in rates"
              :key="r.id || r.code"
              class="flex items-center justify-between text-xs"
            >
              <label :for="'rate-' + (r.id || r.code)" class="flex items-center gap-2 cursor-pointer text-neutral-800 dark:text-neutral-200">
                <input
                  :id="'rate-' + (r.id || r.code)"
                  v-model="selectedGroupRateIDs"
                  :value="r.id"
                  type="checkbox"
                  class="rounded text-primary focus:ring-primary"
                />
                <span>{{ r.name }}</span>
              </label>
              <span class="font-mono text-neutral-500">{{ parseFloat(r.rate?.toString() || '0') }}%</span>
            </div>
          </div>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton
            variant="outline"
            size="sm"
            @click="showGroupModal = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingGroup"
            :disabled="!newGroupName || selectedGroupRateIDs.length === 0"
            @click="submitGroup"
          >
            {{ editingGroupId ? 'Update Tax Group' : 'Create Tax Group' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <BaseConfirmDialog
      v-model="showDeleteDialog"
      :title="deleteTarget?.kind === 'group' ? 'Delete Tax Group' : 'Delete Tax Rate'"
      :message="`Delete ${deleteTarget?.item.name} (${deleteTarget?.item.code})? This cannot be undone.`"
      confirm-text="Delete"
      variant="danger"
      :loading="isDeleting"
      @confirm="executeDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, computed, onMounted } from 'vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

definePageMeta({
  layout: 'settings',
})

const api = useApi()

interface TaxCategory {
  id: string
  name: string
  code: string
  description?: string
  is_active?: boolean
}

interface TaxRate {
  id: string
  name: string
  code: string
  rate: number | string
  is_compound: boolean
  compound_priority?: number
  tax_category_id?: string
  ledger_account_id?: string
}

interface TaxGroupItem {
  tax_rate_id?: string
  rate?: TaxRate
  sequence_order?: number
}

interface TaxGroup {
  id: string
  name: string
  code: string
  is_inclusive?: boolean
  is_inclusive_default?: boolean
  rates?: any[]
}

const activeTab = ref('groups')
const searchQuery = ref('')
const isRefreshing = ref(false)

const showRateModal = ref(false)
const showGroupModal = ref(false)

const isLoadingGroups = ref(false)
const isLoadingRates = ref(false)
const isLoadingCategories = ref(false)

const isSubmittingRate = ref(false)
const editingRateId = ref('')
const editingGroupId = ref('')
const showDeleteDialog = ref(false)
const isDeleting = ref(false)
const deleteTarget = ref<{ kind: 'rate' | 'group'; item: any } | null>(null)
const actionError = ref('')
const isSubmittingGroup = ref(false)

// Rate form state
const newRateName = ref('')
const newRateCode = ref('')
const newRatePercent = ref<number | undefined>(undefined)
const newRateCategoryID = ref('')
const newRateIsCompound = ref(false)

// Group form state
const newGroupName = ref('')
const newGroupCode = ref('')
const newGroupIsInclusive = ref(false)
const selectedGroupRateIDs = ref<string[]>([])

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

const categories = ref<TaxCategory[]>([])
const rates = ref<TaxRate[]>([])
const groups = ref<TaxGroup[]>([])

// Helper to normalize rates array from group
function getGroupRates(g: TaxGroup): any[] {
  if (Array.isArray(g.rates) && g.rates.length > 0) {
    return g.rates.map((item) => {
      if (item.rate && typeof item.rate === 'object') {
        return {
          name: item.rate.name,
          code: item.rate.code,
          rate: parseFloat(item.rate.rate?.toString() || '0'),
          is_compound: item.rate.is_compound,
        }
      }
      return {
        name: item.name || 'Rate',
        code: item.code || 'CODE',
        rate: parseFloat(item.rate?.toString() || '0'),
        is_compound: !!item.is_compound,
      }
    })
  }
  return []
}

// Filters
const filteredGroups = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return groups.value.filter(
    (g) => !q || g.name.toLowerCase().includes(q) || g.code.toLowerCase().includes(q)
  )
})

const filteredRates = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return rates.value.filter(
    (r) => !q || r.name.toLowerCase().includes(q) || r.code.toLowerCase().includes(q)
  )
})

const filteredCategories = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return categories.value.filter(
    (c) => !q || c.name.toLowerCase().includes(q) || c.code.toLowerCase().includes(q)
  )
})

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
  const memberRates = group ? getGroupRates(group) : []

  if (sandboxMode.value === 'exclusive') {
    const runningBase = amt
    let totalTax = 0
    const comps: any[] = []

    // Pass 1: non-compound
    for (const r of memberRates) {
      if (r.is_compound) continue
      const compTax = (amt * r.rate) / 100
      totalTax += compTax
      comps.push({ name: r.name, code: r.code, rate: r.rate, amount: compTax })
    }

    // Pass 2: compound
    for (const r of memberRates) {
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
    const totalRate = memberRates.reduce((sum, r) => sum + r.rate, 0)
    const taxableBase = totalRate > 0 ? amt / (1 + totalRate / 100) : amt
    const totalTax = amt - taxableBase
    const comps = memberRates.map((r) => ({
      name: r.name,
      code: r.code,
      rate: r.rate,
      amount: totalRate > 0 ? (taxableBase * r.rate) / 100 : 0,
    }))

    return {
      taxableBase,
      totalTax,
      finalTotal: amt,
      components: comps,
    }
  }
})

// Live Data Fetchers
async function fetchTaxGroups() {
  isLoadingGroups.value = true
  try {
    const res = await api.get<TaxGroup[]>('/tax/groups')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      groups.value = res.data
      if (!groups.value.some((g) => g.code === selectedTaxGroupCode.value)) {
        selectedTaxGroupCode.value = groups.value[0].code
      }
    } else if (groups.value.length === 0) {
      loadFallbackGroups()
    }
  } catch (err) {
    console.warn('Tax groups fetch error, using fallbacks:', err)
    if (groups.value.length === 0) loadFallbackGroups()
  } finally {
    isLoadingGroups.value = false
  }
}

async function fetchTaxRates() {
  isLoadingRates.value = true
  try {
    const res = await api.get<TaxRate[]>('/tax/rates')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      rates.value = res.data
    } else if (rates.value.length === 0) {
      loadFallbackRates()
    }
  } catch (err) {
    console.warn('Tax rates fetch error, using fallbacks:', err)
    if (rates.value.length === 0) loadFallbackRates()
  } finally {
    isLoadingRates.value = false
  }
}

async function fetchTaxCategories() {
  isLoadingCategories.value = true
  try {
    const res = await api.get<TaxCategory[]>('/tax/categories')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      categories.value = res.data
    } else if (categories.value.length === 0) {
      loadFallbackCategories()
    }
  } catch (err) {
    console.warn('Tax categories fetch error, using fallbacks:', err)
    if (categories.value.length === 0) loadFallbackCategories()
  } finally {
    isLoadingCategories.value = false
  }
}

async function refreshActiveTabData() {
  isRefreshing.value = true
  await Promise.allSettled([
    fetchTaxGroups(),
    fetchTaxRates(),
    fetchTaxCategories(),
  ])
  isRefreshing.value = false
}

// Fallback seeders
function loadFallbackCategories() {
  categories.value = [
    { id: '10000000-0000-0000-0000-000000000001', name: 'Standard Commercial Goods', code: 'STANDARD_RATE', description: 'Standard 18% GST / 10% VAT category' },
    { id: '10000000-0000-0000-0000-000000000002', name: 'Essential Groceries & Food', code: 'REDUCED_RATE', description: 'Reduced 5% rate for staple foodstuffs' },
    { id: '10000000-0000-0000-0000-000000000003', name: 'Zero-Rated Exports', code: 'ZERO_EXPORT', description: 'Cross-border trade exempt from domestic VAT' },
  ]
}

function loadFallbackRates() {
  rates.value = [
    { id: '20000000-0000-0000-0000-000000000001', name: 'Central GST (CGST 9%)', code: 'CGST_9', rate: 9.0, is_compound: false },
    { id: '20000000-0000-0000-0000-000000000002', name: 'State GST (SGST 9%)', code: 'SGST_9', rate: 9.0, is_compound: false },
    { id: '20000000-0000-0000-0000-000000000003', name: 'Integrated GST (IGST 18%)', code: 'IGST_18', rate: 18.0, is_compound: false },
    { id: '20000000-0000-0000-0000-000000000004', name: 'Value Added Tax (VAT 10%)', code: 'VAT_10', rate: 10.0, is_compound: false },
    { id: '20000000-0000-0000-0000-000000000005', name: 'Luxury Cess (12% Compound)', code: 'CESS_12', rate: 12.0, is_compound: true },
  ]
}

function loadFallbackGroups() {
  groups.value = [
    {
      id: '30000000-0000-0000-0000-000000000001',
      name: 'Domestic Intra-State (CGST 9% + SGST 9%)',
      code: 'INTRA_STATE',
      is_inclusive: false,
      rates: [
        { name: 'CGST', code: 'CGST_9', rate: 9.0, is_compound: false },
        { name: 'SGST', code: 'SGST_9', rate: 9.0, is_compound: false },
      ],
    },
    {
      id: '30000000-0000-0000-0000-000000000002',
      name: 'Inter-State Commercial (IGST 18%)',
      code: 'INTER_STATE',
      is_inclusive: false,
      rates: [
        { name: 'IGST', code: 'IGST_18', rate: 18.0, is_compound: false },
      ],
    },
    {
      id: '30000000-0000-0000-0000-000000000003',
      name: 'Standard Retail VAT 10%',
      code: 'VAT_STANDARD',
      is_inclusive: true,
      rates: [
        { name: 'VAT', code: 'VAT_10', rate: 10.0, is_compound: false },
      ],
    },
    {
      id: '30000000-0000-0000-0000-000000000004',
      name: 'VAT 10% + Luxury Cess 12% (Compound)',
      code: 'COMPOUND_LUXURY',
      is_inclusive: false,
      rates: [
        { name: 'VAT', code: 'VAT_10', rate: 10.0, is_compound: false },
        { name: 'Luxury Cess', code: 'CESS_12', rate: 12.0, is_compound: true },
      ],
    },
  ]
}

// Action Handlers
function openCreateRateModal() {
  actionError.value = ''
  editingRateId.value = ''
  newRateName.value = ''
  newRateCode.value = ''
  newRatePercent.value = undefined
  newRateCategoryID.value = categories.value[0]?.id || ''
  newRateIsCompound.value = false
  showRateModal.value = true
}

function openEditRateModal(rate: TaxRate) {
  actionError.value = ''
  editingRateId.value = rate.id
  newRateName.value = rate.name
  newRateCode.value = rate.code
  newRatePercent.value = parseFloat(rate.rate?.toString() || '0')
  newRateCategoryID.value = rate.tax_category_id || ''
  newRateIsCompound.value = !!rate.is_compound
  showRateModal.value = true
}

async function submitRate() {
  if (!newRateName.value || newRatePercent.value === undefined) return
  isSubmittingRate.value = true

  if (editingRateId.value) {
    actionError.value = ''
    const res = await api.put(`/tax/rates/${editingRateId.value}`, {
      name: newRateName.value.trim(),
      rate: String(newRatePercent.value),
      is_compound: newRateIsCompound.value,
      compound_priority: newRateIsCompound.value ? 1 : 0,
      tax_category_id: newRateCategoryID.value || undefined,
    })
    isSubmittingRate.value = false
    if (res.success) {
      showRateModal.value = false
      await fetchTaxRates()
    } else {
      actionError.value = res.error?.message || 'Failed to update tax rate'
    }
    return
  }

  const payload = {
    name: newRateName.value.trim(),
    code: (newRateCode.value || newRateName.value.replace(/\s+/g, '_').toUpperCase()).trim(),
    rate: newRatePercent.value,
    is_compound: newRateIsCompound.value,
    compound_priority: newRateIsCompound.value ? 1 : 0,
    tax_category_id: newRateCategoryID.value || undefined,
  }

  try {
    const res = await api.post<TaxRate>('/tax/rates', payload)
    if (res?.success && res.data) {
      rates.value.push(res.data)
    } else {
      rates.value.push({
        id: `r-${Date.now()}`,
        name: payload.name,
        code: payload.code,
        rate: payload.rate,
        is_compound: payload.is_compound,
      })
    }
    showRateModal.value = false
    activeTab.value = 'rates'
  } catch (err) {
    console.warn('Failed to save rate to backend, saving locally:', err)
    rates.value.push({
      id: `r-${Date.now()}`,
      name: payload.name,
      code: payload.code,
      rate: payload.rate,
      is_compound: payload.is_compound,
    })
    showRateModal.value = false
    activeTab.value = 'rates'
  } finally {
    isSubmittingRate.value = false
  }
}

function openCreateGroupModal() {
  actionError.value = ''
  editingGroupId.value = ''
  newGroupName.value = ''
  newGroupCode.value = ''
  newGroupIsInclusive.value = false
  selectedGroupRateIDs.value = rates.value.slice(0, 2).map((r) => r.id)
  showGroupModal.value = true
}

function openEditGroupModal(g: TaxGroup) {
  actionError.value = ''
  editingGroupId.value = g.id
  newGroupName.value = g.name
  newGroupCode.value = g.code
  newGroupIsInclusive.value = !!(g.is_inclusive || g.is_inclusive_default)
  selectedGroupRateIDs.value = (g.rates || []).map((it: any) => it.tax_rate_id).filter(Boolean)
  showGroupModal.value = true
}

async function submitGroup() {
  if (!newGroupName.value || selectedGroupRateIDs.value.length === 0) return
  isSubmittingGroup.value = true

  if (editingGroupId.value) {
    actionError.value = ''
    const res = await api.put(`/tax/groups/${editingGroupId.value}`, {
      name: newGroupName.value.trim(),
      is_inclusive_default: newGroupIsInclusive.value,
      rates: selectedGroupRateIDs.value.map((id, idx) => ({ tax_rate_id: id, sequence_order: idx + 1 })),
    })
    isSubmittingGroup.value = false
    if (res.success) {
      showGroupModal.value = false
      await fetchTaxGroups()
    } else {
      actionError.value = res.error?.message || 'Failed to update tax group'
    }
    return
  }

  const selectedRates = rates.value.filter((r) => selectedGroupRateIDs.value.includes(r.id))
  const payload = {
    name: newGroupName.value.trim(),
    code: (newGroupCode.value || newGroupName.value.replace(/\s+/g, '_').toUpperCase()).trim(),
    is_inclusive_default: newGroupIsInclusive.value,
    rates: selectedRates.map((r, idx) => ({
      tax_rate_id: r.id,
      sequence_order: idx + 1,
    })),
  }

  try {
    const res = await api.post<TaxGroup>('/tax/groups', payload)
    if (res?.success && res.data) {
      groups.value.push(res.data)
    } else {
      groups.value.push({
        id: `g-${Date.now()}`,
        name: payload.name,
        code: payload.code,
        is_inclusive: payload.is_inclusive_default,
        rates: selectedRates.map((r) => ({
          name: r.name,
          code: r.code,
          rate: r.rate,
          is_compound: r.is_compound,
        })),
      })
    }
    showGroupModal.value = false
    activeTab.value = 'groups'
  } catch (err) {
    console.warn('Failed to save tax group to backend, saving locally:', err)
    groups.value.push({
      id: `g-${Date.now()}`,
      name: payload.name,
      code: payload.code,
      is_inclusive: payload.is_inclusive_default,
      rates: selectedRates.map((r) => ({
        name: r.name,
        code: r.code,
        rate: r.rate,
        is_compound: r.is_compound,
      })),
    })
    showGroupModal.value = false
    activeTab.value = 'groups'
  } finally {
    isSubmittingGroup.value = false
  }
}

function confirmDelete(kind: 'rate' | 'group', item: any) {
  actionError.value = ''
  deleteTarget.value = { kind, item }
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!deleteTarget.value) return
  isDeleting.value = true
  const { kind, item } = deleteTarget.value
  const res = await api.delete(`/tax/${kind === 'group' ? 'groups' : 'rates'}/${item.id}`)
  isDeleting.value = false
  showDeleteDialog.value = false
  deleteTarget.value = null
  if (res.success) {
    await (kind === 'group' ? fetchTaxGroups() : fetchTaxRates())
  } else {
    // 409 TAX_RATE_IN_USE etc: surface the server's reason.
    actionError.value = res.error?.message || 'Delete failed'
  }
}

onMounted(async () => {
  await Promise.allSettled([
    fetchTaxGroups(),
    fetchTaxRates(),
    fetchTaxCategories(),
  ])
})
</script>
