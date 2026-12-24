<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Customer Relationship Management (CRM)
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Commercial B2B Accounts, Credit Terms, and Retail Clients
        </p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton
          variant="secondary"
          size="sm"
          @click="fetchCustomers"
        >
          <i class="ri-refresh-line mr-2" />
          Refresh
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          @click="openCreateDrawer"
        >
          <i class="ri-user-add-line mr-2" />
          New Customer
        </BaseButton>
      </div>
    </div>

    <!-- CRM Financial Metrics Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Accounts</span>
          <i class="ri-team-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ metrics.total_customers || customers.length }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-400 mt-2">
          <span>Corporate: {{ metrics.business_customers }}</span>
          <span>Retail: {{ metrics.individual_customers }}</span>
        </div>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Credit Extended</span>
          <i class="ri-bank-card-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          ${{ formatCurrency(metrics.total_credit_limit) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Approved organizational credit</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">AR Balance Outstanding</span>
          <i class="ri-time-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          ${{ formatCurrency(metrics.total_outstanding_balance) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Active commercial receivables</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Credit Risk Alerts</span>
          <i class="ri-alert-line text-lg text-red-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-red-600 dark:text-red-400">
          {{ metrics.credit_warning_count }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Accounts exceeding 80% credit limit</span>
      </BaseCard>
    </div>

    <!-- Filter & Search Controls -->
    <BaseCard class="p-4 space-y-4">
      <div class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800 pb-4">
        <!-- Quick Filter Buttons -->
        <div class="flex items-center gap-2 overflow-x-auto w-full sm:w-auto">
          <button
            v-for="flt in typeFilters"
            :key="flt.id"
            type="button"
            :class="[
              'px-4 py-2 rounded-md text-xs font-medium transition-colors shrink-0',
              activeFilter === flt.id
                ? 'bg-primary text-white shadow-xs'
                : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-700',
            ]"
            @click="activeFilter = flt.id"
          >
            {{ flt.label }}
          </button>
        </div>

        <!-- Search Bar -->
        <div class="relative w-full sm:w-72">
          <i class="ri-search-line absolute left-4 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Search by customer name, phone, email..."
            class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
          />
        </div>
      </div>

      <!-- Customer Directory Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Customer</th>
              <th class="py-2 px-4">Account Type</th>
              <th class="py-2 px-4">Contact</th>
              <th class="py-2 px-4">Credit Utilization</th>
              <th class="py-2 px-4">Terms</th>
              <th class="py-2 px-4 text-center">Status</th>
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <tr v-if="loading">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-loader-4-line animate-spin text-xl mr-2 text-primary" />
                Loading customer directory...
              </td>
            </tr>
            <tr v-else-if="filteredCustomers.length === 0">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                No customer accounts found. Click "New Customer" to register one.
              </td>
            </tr>
            <tr
              v-for="cust in filteredCustomers"
              :key="cust.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
            >
              <!-- Customer Identity -->
              <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <div
                    :class="[
                      'w-8 h-8 rounded-lg flex items-center justify-center font-semibold text-xs shrink-0',
                      cust.customer_type === 'business'
                        ? 'bg-primary-tint text-primary dark:bg-primary/20 dark:text-neutral-200'
                        : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
                    ]"
                  >
                    <i :class="cust.customer_type === 'business' ? 'ri-building-line' : 'ri-user-line'" />
                  </div>
                  <div>
                    <div class="font-semibold text-neutral-900 dark:text-neutral-100">{{ cust.name }}</div>
                    <div v-if="cust.tax_id" class="text-2xs text-neutral-400 font-mono">
                      Tax ID: {{ cust.tax_id }}
                    </div>
                  </div>
                </div>
              </td>

              <!-- Type Badge -->
              <td class="py-4 px-4">
                <BaseBadge
                  :variant="cust.customer_type === 'business' ? 'primary' : 'neutral'"
                  size="sm"
                >
                  {{ cust.customer_type === 'business' ? 'B2B Corporate' : 'Retail Client' }}
                </BaseBadge>
              </td>

              <!-- Contact -->
              <td class="py-4 px-4 text-neutral-600 dark:text-neutral-300">
                <div class="flex flex-col">
                  <span v-if="cust.email" class="truncate">{{ cust.email }}</span>
                  <span v-if="cust.phone" class="text-2xs text-neutral-400 font-mono">{{ cust.phone }}</span>
                  <span v-if="!cust.email && !cust.phone" class="text-neutral-400">—</span>
                </div>
              </td>

              <!-- Credit Utilization Progress Bar -->
              <td class="py-4 px-4 min-w-48">
                <div class="space-y-1">
                  <div class="flex items-center justify-between text-2xs">
                    <span class="font-mono text-neutral-700 dark:text-neutral-300">
                      ${{ formatCurrency(cust.current_balance) }} / ${{ formatCurrency(cust.credit_limit) }}
                    </span>
                    <span
                      :class="[
                        'font-medium',
                        cust.credit_usage_percent >= 80 ? 'text-red-500 font-semibold' : cust.credit_usage_percent >= 50 ? 'text-amber-500' : 'text-neutral-400'
                      ]"
                    >
                      {{ cust.credit_usage_percent.toFixed(0) }}%
                    </span>
                  </div>
                  <div class="w-full bg-neutral-200 dark:bg-neutral-700 h-1.5 rounded-full overflow-hidden">
                    <div
                      :class="[
                        'h-full rounded-full transition-all duration-300',
                        cust.credit_usage_percent >= 80 ? 'bg-red-500' : cust.credit_usage_percent >= 50 ? 'bg-amber-500' : 'bg-primary'
                      ]"
                      :style="{ width: `${Math.min(cust.credit_usage_percent, 100)}%` }"
                    />
                  </div>
                </div>
              </td>

              <!-- Terms -->
              <td class="py-4 px-4 font-mono text-neutral-600 dark:text-neutral-300">
                <span v-if="cust.payment_terms_days === 0" class="text-neutral-400">Immediate (Net 0)</span>
                <span v-else>Net {{ cust.payment_terms_days }} Days</span>
              </td>

              <!-- Status -->
              <td class="py-4 px-4 text-center">
                <BaseBadge
                  :variant="cust.is_active ? 'success' : 'neutral'"
                  size="sm"
                >
                  {{ cust.is_active ? 'Active' : 'Inactive' }}
                </BaseBadge>
              </td>

              <!-- Actions -->
              <td class="py-4 px-4 text-right">
                <div class="flex items-center justify-end gap-2">
                  <button
                    type="button"
                    class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                    title="View Customer Profile"
                    @click="openDetailDrawer(cust)"
                  >
                    <i class="ri-eye-line text-sm" />
                  </button>
                  <button
                    type="button"
                    class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                    title="Edit Customer"
                    @click="openEditDrawer(cust)"
                  >
                    <i class="ri-edit-line text-sm" />
                  </button>
                  <button
                    type="button"
                    class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors"
                    title="Deactivate Customer Account"
                    @click="confirmDelete(cust)"
                  >
                    <i class="ri-delete-bin-line text-sm" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create / Edit Customer Slide-Over Drawer -->
    <div
      v-if="drawerOpen"
      class="fixed inset-0 z-50 flex justify-end bg-neutral-900/40 backdrop-blur-xs transition-opacity"
      @click.self="drawerOpen = false"
    >
      <div class="w-full max-w-xl bg-white dark:bg-neutral-900 h-full shadow-2xl flex flex-col justify-between overflow-y-auto">
        <div class="p-6 space-y-6">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                {{ editingCustomer ? 'Edit Customer Profile' : 'New Customer Account' }}
              </h3>
              <p class="text-xs text-neutral-400 mt-0.5">
                Configure commercial terms, credit limit, and addresses
              </p>
            </div>
            <button
              type="button"
              class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-400 hover:text-neutral-600 transition-colors"
              @click="drawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <form class="space-y-4" @submit.prevent="saveCustomer">
            <!-- Customer Type Selector -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                Account Classification
              </label>
              <div class="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  :class="[
                    'py-2 px-4 rounded-md text-xs font-medium flex items-center justify-center gap-2 border transition-colors',
                    form.customer_type === 'business'
                      ? 'border-primary bg-primary-tint text-primary dark:bg-primary/20 dark:border-primary'
                      : 'border-neutral-200 dark:border-neutral-700 text-neutral-600 dark:text-neutral-400'
                  ]"
                  @click="form.customer_type = 'business'"
                >
                  <i class="ri-building-line text-sm" />
                  B2B Corporate Client
                </button>
                <button
                  type="button"
                  :class="[
                    'py-2 px-4 rounded-md text-xs font-medium flex items-center justify-center gap-2 border transition-colors',
                    form.customer_type === 'individual'
                      ? 'border-primary bg-primary-tint text-primary dark:bg-primary/20 dark:border-primary'
                      : 'border-neutral-200 dark:border-neutral-700 text-neutral-600 dark:text-neutral-400'
                  ]"
                  @click="form.customer_type = 'individual'"
                >
                  <i class="ri-user-line text-sm" />
                  Retail / Individual
                </button>
              </div>
            </div>

            <!-- Customer Name -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                Customer / Corporate Legal Name *
              </label>
              <input
                v-model="form.name"
                type="text"
                required
                placeholder="e.g. Apex Commercial Logistics LLC"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
              />
            </div>

            <!-- Contact Information Grid -->
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Primary Phone
                </label>
                <input
                  v-model="form.phone"
                  type="text"
                  placeholder="+1 (555) 0192"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                />
              </div>

              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Corporate Email
                </label>
                <input
                  v-model="form.email"
                  type="email"
                  placeholder="accounts@apexlogistics.com"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                />
              </div>
            </div>

            <!-- Tax ID & Exemption -->
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 items-center">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Tax Registration ID (VAT / GST / EIN)
                </label>
                <input
                  v-model="form.tax_id"
                  type="text"
                  placeholder="US-EIN-992384"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary font-mono"
                />
              </div>

              <div class="pt-4">
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    v-model="form.is_tax_exempt"
                    type="checkbox"
                    class="rounded border-neutral-300 text-primary focus:ring-primary"
                  />
                  <span class="text-xs text-neutral-700 dark:text-neutral-300">Tax Exempt Account</span>
                </label>
              </div>
            </div>

            <!-- Credit Limit & Terms -->
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 border-t border-neutral-200 dark:border-neutral-800 pt-4">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Authorized Credit Limit ($)
                </label>
                <input
                  v-model.number="form.credit_limit"
                  type="number"
                  step="0.01"
                  min="0"
                  placeholder="10000.00"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary font-mono"
                />
              </div>

              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Payment Terms
                </label>
                <select
                  v-model.number="form.payment_terms_days"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
                >
                  <option :value="0">Immediate Settlement (Net 0)</option>
                  <option :value="15">Net 15 Days</option>
                  <option :value="30">Net 30 Days</option>
                  <option :value="60">Net 60 Days</option>
                  <option :value="90">Net 90 Days</option>
                </select>
              </div>
            </div>

            <!-- Billing Address -->
            <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 space-y-2">
              <span class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
                Billing Address
              </span>
              <div class="space-y-2">
                <input
                  v-model="form.billing_address.street"
                  type="text"
                  placeholder="Street Address"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                />
                <div class="grid grid-cols-2 gap-2">
                  <input
                    v-model="form.billing_address.city"
                    type="text"
                    placeholder="City"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                  <input
                    v-model="form.billing_address.state"
                    type="text"
                    placeholder="State / Province"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                </div>
                <div class="grid grid-cols-2 gap-2">
                  <input
                    v-model="form.billing_address.postal_code"
                    type="text"
                    placeholder="Postal Code"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                  <input
                    v-model="form.billing_address.country"
                    type="text"
                    placeholder="Country"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                </div>
              </div>
            </div>

            <!-- Shipping Address -->
            <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 space-y-2">
              <div class="flex items-center justify-between">
                <span class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
                  Shipping Address
                </span>
                <button
                  type="button"
                  class="text-2xs text-primary hover:underline"
                  @click="copyBillingToShipping"
                >
                  Copy from Billing
                </button>
              </div>
              <div class="space-y-2">
                <input
                  v-model="form.shipping_address.street"
                  type="text"
                  placeholder="Warehouse / Shipping Street Address"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                />
                <div class="grid grid-cols-2 gap-2">
                  <input
                    v-model="form.shipping_address.city"
                    type="text"
                    placeholder="City"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                  <input
                    v-model="form.shipping_address.state"
                    type="text"
                    placeholder="State"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
                  />
                </div>
              </div>
            </div>
          </form>
        </div>

        <!-- Drawer Footer -->
        <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-end gap-2 bg-neutral-50 dark:bg-neutral-950">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="drawerOpen = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="saving"
            @click="saveCustomer"
          >
            <i class="ri-check-line mr-2" />
            {{ editingCustomer ? 'Update Profile' : 'Save Customer' }}
          </BaseButton>
        </div>
      </div>
    </div>

    <!-- Customer Detail / Statement Drawer -->
    <div
      v-if="detailDrawerOpen && selectedCustomer"
      class="fixed inset-0 z-50 flex justify-end bg-neutral-900/40 backdrop-blur-xs transition-opacity"
      @click.self="detailDrawerOpen = false"
    >
      <div class="w-full max-w-lg bg-white dark:bg-neutral-900 h-full shadow-2xl flex flex-col justify-between overflow-y-auto">
        <div class="p-6 space-y-6">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div class="flex items-center gap-3">
              <div class="w-10 h-10 rounded-lg bg-primary-tint text-primary flex items-center justify-center font-semibold">
                <i :class="selectedCustomer.customer_type === 'business' ? 'ri-building-line text-lg' : 'ri-user-line text-lg'" />
              </div>
              <div>
                <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ selectedCustomer.name }}
                </h3>
                <span class="text-xs text-neutral-400 font-mono">
                  {{ selectedCustomer.tax_id ? `Tax ID: ${selectedCustomer.tax_id}` : 'Tax ID: Not Set' }}
                </span>
              </div>
            </div>
            <button
              type="button"
              class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-400 hover:text-neutral-600 transition-colors"
              @click="detailDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <!-- Financial Exposure Metrics -->
          <div class="grid grid-cols-2 gap-4">
            <BaseCard class="p-4 space-y-1">
              <div class="text-2xs text-neutral-500 uppercase tracking-wider font-medium">Credit Limit</div>
              <div class="text-lg font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                ${{ formatCurrency(selectedCustomer.credit_limit) }}
              </div>
            </BaseCard>

            <BaseCard class="p-4 space-y-1">
              <div class="text-2xs text-neutral-500 uppercase tracking-wider font-medium">Current Balance</div>
              <div class="text-lg font-semibold font-mono text-amber-600 dark:text-amber-400">
                ${{ formatCurrency(selectedCustomer.current_balance) }}
              </div>
            </BaseCard>
          </div>

          <!-- Account Details Card -->
          <BaseCard class="p-4 space-y-3">
            <div class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
              Account Attributes
            </div>
            <div class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
              <div class="py-2 flex justify-between">
                <span class="text-neutral-500">Account Type</span>
                <span class="font-medium text-neutral-900 dark:text-neutral-100 capitalize">{{ selectedCustomer.customer_type }}</span>
              </div>
              <div class="py-2 flex justify-between">
                <span class="text-neutral-500">Payment Terms</span>
                <span class="font-medium text-neutral-900 dark:text-neutral-100">Net {{ selectedCustomer.payment_terms_days }} Days</span>
              </div>
              <div class="py-2 flex justify-between">
                <span class="text-neutral-500">Tax Exempt</span>
                <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ selectedCustomer.is_tax_exempt ? 'Yes' : 'No' }}</span>
              </div>
              <div class="py-2 flex justify-between">
                <span class="text-neutral-500">Phone</span>
                <span class="font-mono text-neutral-900 dark:text-neutral-100">{{ selectedCustomer.phone || '—' }}</span>
              </div>
              <div class="py-2 flex justify-between">
                <span class="text-neutral-500">Email</span>
                <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ selectedCustomer.email || '—' }}</span>
              </div>
            </div>
          </BaseCard>

          <!-- Addresses -->
          <BaseCard class="p-4 space-y-3">
            <div class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
              Addresses
            </div>
            <div class="text-xs space-y-2">
              <div>
                <span class="font-medium text-neutral-700 dark:text-neutral-300">Billing Address:</span>
                <p class="text-neutral-500 mt-0.5">
                  {{ formatAddress(selectedCustomer.billing_address) }}
                </p>
              </div>
              <div class="pt-2 border-t border-neutral-100 dark:border-neutral-800">
                <span class="font-medium text-neutral-700 dark:text-neutral-300">Shipping Address:</span>
                <p class="text-neutral-500 mt-0.5">
                  {{ formatAddress(selectedCustomer.shipping_address) }}
                </p>
              </div>
            </div>
          </BaseCard>
        </div>

        <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-neutral-50 dark:bg-neutral-950">
          <NuxtLink
            to="/sales"
            class="text-xs text-primary font-medium hover:underline flex items-center gap-1"
          >
            <i class="ri-file-list-3-line" />
            Go to Sales & Quotations
          </NuxtLink>
          <div class="flex items-center gap-2">
            <BaseButton
              v-if="selectedCustomer"
              variant="outline"
              size="sm"
              class="text-rose-600 dark:text-rose-400 border-rose-200 dark:border-rose-900/50 hover:bg-rose-50 dark:hover:bg-rose-950/30"
              @click="confirmDelete(selectedCustomer)"
            >
              <i class="ri-delete-bin-line mr-1" />
              Deactivate
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              @click="openEditDrawer(selectedCustomer)"
            >
              <i class="ri-edit-line mr-2" />
              Edit Profile
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Confirm Deletion Dialog -->
    <BaseConfirmDialog
      v-model="showDeleteDialog"
      title="Deactivate Customer Account"
      :message="`Are you sure you want to deactivate ${customerToDelete?.name}? Outstanding balances and billing history will remain archived.`"
      confirm-text="Deactivate Customer"
      variant="danger"
      :loading="isDeleting"
      @confirm="executeDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'

interface Customer {
  id: string
  organization_id: string
  customer_type: 'individual' | 'business'
  name: string
  phone?: string
  email?: string
  tax_id?: string
  credit_limit: number
  current_balance: number
  credit_usage_percent: number
  payment_terms_days: number
  billing_address?: Record<string, string>
  shipping_address?: Record<string, string>
  is_tax_exempt: boolean
  is_active: boolean
  created_at: string
}

interface CRMMetrics {
  total_customers: number
  business_customers: number
  individual_customers: number
  total_credit_limit: number
  total_outstanding_balance: number
  credit_warning_count: number
  active_quotations_count: number
  total_quoted_amount: number
}

const api = useApi()
const customers = ref<Customer[]>([])
const loading = ref(false)
const saving = ref(false)
const searchQuery = ref('')
const activeFilter = ref('all')
const drawerOpen = ref(false)
const detailDrawerOpen = ref(false)
const editingCustomer = ref<Customer | null>(null)
const selectedCustomer = ref<Customer | null>(null)

const metrics = reactive<CRMMetrics>({
  total_customers: 0,
  business_customers: 0,
  individual_customers: 0,
  total_credit_limit: 0,
  total_outstanding_balance: 0,
  credit_warning_count: 0,
  active_quotations_count: 0,
  total_quoted_amount: 0,
})

const typeFilters = [
  { id: 'all', label: 'All Accounts' },
  { id: 'business', label: 'B2B Corporate' },
  { id: 'individual', label: 'Retail Clients' },
  { id: 'warning', label: 'Credit Risk (>80%)' },
]

const form = reactive({
  customer_type: 'business' as 'individual' | 'business',
  name: '',
  phone: '',
  email: '',
  tax_id: '',
  credit_limit: 10000,
  payment_terms_days: 30,
  is_tax_exempt: false,
  billing_address: {
    street: '',
    city: '',
    state: '',
    postal_code: '',
    country: 'United States',
  },
  shipping_address: {
    street: '',
    city: '',
    state: '',
    postal_code: '',
    country: 'United States',
  },
})

const filteredCustomers = computed(() => {
  return customers.value.filter((cust) => {
    // Type filter
    if (activeFilter.value === 'business' && cust.customer_type !== 'business') return false
    if (activeFilter.value === 'individual' && cust.customer_type !== 'individual') return false
    if (activeFilter.value === 'warning' && cust.credit_usage_percent < 80) return false

    // Search query
    if (searchQuery.value) {
      const q = searchQuery.value.toLowerCase()
      const matchName = cust.name.toLowerCase().includes(q)
      const matchPhone = cust.phone?.toLowerCase().includes(q)
      const matchEmail = cust.email?.toLowerCase().includes(q)
      const matchTax = cust.tax_id?.toLowerCase().includes(q)
      return matchName || matchPhone || matchEmail || matchTax
    }

    return true
  })
})

function formatCurrency(val: number): string {
  return (val || 0).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

function formatAddress(addr?: Record<string, string>): string {
  if (!addr || !addr.street) return 'No address on file'
  const parts = [addr.street, addr.city, addr.state, addr.postal_code, addr.country].filter(Boolean)
  return parts.join(', ')
}

function copyBillingToShipping() {
  form.shipping_address = { ...form.billing_address }
}

async function fetchMetrics() {
  try {
    const res = await api.get<CRMMetrics>('/crm/metrics')
    if (res.success && res.data) {
      Object.assign(metrics, res.data)
    }
  } catch (err) {
    console.error('Failed to load CRM metrics', err)
  }
}

async function fetchCustomers() {
  loading.value = true
  try {
    const res = await api.get<Customer[]>('/crm/customers')
    if (res.success && res.data) {
      customers.value = res.data
    }
    await fetchMetrics()
  } catch (err) {
    console.error('Failed to load customers', err)
  } finally {
    loading.value = false
  }
}

function openCreateDrawer() {
  editingCustomer.value = null
  form.customer_type = 'business'
  form.name = ''
  form.phone = ''
  form.email = ''
  form.tax_id = ''
  form.credit_limit = 10000
  form.payment_terms_days = 30
  form.is_tax_exempt = false
  form.billing_address = { street: '', city: '', state: '', postal_code: '', country: 'United States' }
  form.shipping_address = { street: '', city: '', state: '', postal_code: '', country: 'United States' }
  drawerOpen.value = true
}

function openEditDrawer(cust: Customer) {
  editingCustomer.value = cust
  form.customer_type = cust.customer_type
  form.name = cust.name
  form.phone = cust.phone || ''
  form.email = cust.email || ''
  form.tax_id = cust.tax_id || ''
  form.credit_limit = cust.credit_limit
  form.payment_terms_days = cust.payment_terms_days
  form.is_tax_exempt = cust.is_tax_exempt
  form.billing_address = {
    street: cust.billing_address?.street || '',
    city: cust.billing_address?.city || '',
    state: cust.billing_address?.state || '',
    postal_code: cust.billing_address?.postal_code || '',
    country: cust.billing_address?.country || 'United States',
  }
  form.shipping_address = {
    street: cust.shipping_address?.street || '',
    city: cust.shipping_address?.city || '',
    state: cust.shipping_address?.state || '',
    postal_code: cust.shipping_address?.postal_code || '',
    country: cust.shipping_address?.country || 'United States',
  }
  detailDrawerOpen.value = false
  drawerOpen.value = true
}

function openDetailDrawer(cust: Customer) {
  selectedCustomer.value = cust
  detailDrawerOpen.value = true
}

async function saveCustomer() {
  if (!form.name.trim()) return
  saving.value = true
  try {
    let res: any
    if (editingCustomer.value) {
      res = await api.put<Customer>(`/crm/customers/${editingCustomer.value.id}`, form)
    } else {
      res = await api.post<Customer>('/crm/customers', form)
    }
    if (res.success && res.data) {
      const saved = res.data
      if (editingCustomer.value) {
        const idx = customers.value.findIndex(c => c.id === saved.id)
        if (idx !== -1) customers.value[idx] = saved
      } else {
        customers.value.unshift(saved)
      }
      drawerOpen.value = false
      await fetchCustomers()
    }
  } catch (err) {
    console.error('Failed to save customer', err)
  } finally {
    saving.value = false
  }
}

const showDeleteDialog = ref(false)
const customerToDelete = ref<Customer | null>(null)
const isDeleting = ref(false)

function confirmDelete(cust: Customer) {
  customerToDelete.value = cust
  showDeleteDialog.value = true
}

async function executeDelete() {
  if (!customerToDelete.value) return
  isDeleting.value = true
  try {
    const res = await api.delete(`/crm/customers/${customerToDelete.value.id}`)
    if (res.success) {
      showDeleteDialog.value = false
      detailDrawerOpen.value = false
      customerToDelete.value = null
      await fetchCustomers()
    }
  } catch (err) {
    console.error('Failed to deactivate customer', err)
  } finally {
    isDeleting.value = false
  }
}

onMounted(() => {
  fetchCustomers()
})
</script>
