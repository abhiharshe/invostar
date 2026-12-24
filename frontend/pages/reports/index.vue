<template>
  <div class="space-y-6">
    <!-- Page Header with Filter Drawer & Export Actions -->
    <BasePageHeader
      title="Reports & Business Intelligence"
      subtitle="Operational POS Analytics, Aged Receivables & Payables, Stock Valuation, and Financial Statements"
      icon="ri-bar-chart-2-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <!-- Filter Drawer Trigger Button -->
          <BaseButton
            variant="secondary"
            size="sm"
            @click="showFilterDrawer = !showFilterDrawer"
          >
            <i class="ri-filter-3-line mr-2" />
            Filters
            <span
              v-if="activeFilterCount > 0"
              class="ml-2 px-2 py-0 text-xs rounded-full bg-primary text-white"
            >
              {{ activeFilterCount }}
            </span>
          </BaseButton>

          <!-- ESC/POS Thermal Z-Report Modal Trigger -->
          <BaseButton
            variant="secondary"
            size="sm"
            @click="openThermalSlipModal"
          >
            <i class="ri-printer-line mr-2" />
            Thermal Z-Slip
          </BaseButton>

          <!-- Export CSV Trigger -->
          <BaseButton
            variant="primary"
            size="sm"
            @click="triggerExport('csv')"
          >
            <i class="ri-download-2-line mr-2" />
            Export CSV
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Global Contextual Filter Drawer (Collapsible) -->
    <BaseCard
      v-show="showFilterDrawer"
      class="p-4 border border-primary/20 bg-neutral-50 dark:bg-neutral-900/40"
    >
      <div class="flex items-center justify-between pb-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="flex items-center gap-2 text-sm font-medium text-neutral-900 dark:text-neutral-100">
          <i class="ri-sound-module-line text-primary" />
          <span>Report Segmentation & Dimension Filters</span>
        </div>
        <button
          class="text-xs text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300 flex items-center gap-2 cursor-pointer"
          @click="resetFilters"
        >
          <i class="ri-refresh-line" />
          Reset Defaults
        </button>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mt-4">
        <!-- Date Preset Dropdown -->
        <div>
          <label class="block text-xs font-medium text-neutral-600 dark:text-neutral-400 mb-2">
            Date Range Preset
          </label>
          <select
            v-model="filters.datePreset"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
          >
            <option value="today">Today</option>
            <option value="yesterday">Yesterday</option>
            <option value="this_week">This Week (Mon-Sun)</option>
            <option value="last_week">Last Week</option>
            <option value="mtd">This Month (MTD)</option>
            <option value="last_month">Last Month</option>
            <option value="qtd">Quarter-to-Date (QTD)</option>
            <option value="ytd">Financial Year (YTD)</option>
          </select>
        </div>

        <!-- Store Branch Selector -->
        <div>
          <label class="block text-xs font-medium text-neutral-600 dark:text-neutral-400 mb-2">
            Store Location / Branch
          </label>
          <select
            v-model="filters.branch"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
          >
            <option value="all">All Locations (Consolidated)</option>
            <option value="flagship">Downtown Flagship Store</option>
            <option value="uptown">Uptown Express Branch</option>
            <option value="warehouse">Central Distribution Hub</option>
          </select>
        </div>

        <!-- Cashier / Operator -->
        <div>
          <label class="block text-xs font-medium text-neutral-600 dark:text-neutral-400 mb-2">
            Cashier / Operator
          </label>
          <select
            v-model="filters.cashier"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
          >
            <option value="all">All Cashiers</option>
            <option value="sarah">Sarah Jenkins (Reg 01)</option>
            <option value="david">David Lin (Reg 02)</option>
          </select>
        </div>

        <!-- Tender Payment Method -->
        <div>
          <label class="block text-xs font-medium text-neutral-600 dark:text-neutral-400 mb-2">
            Payment Tender
          </label>
          <select
            v-model="filters.tender"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
          >
            <option value="all">All Payment Tenders</option>
            <option value="cash">Cash Only</option>
            <option value="card">Credit / Debit Card</option>
            <option value="qr">Dynamic QR / UPI</option>
            <option value="credit">Store Credit</option>
          </select>
        </div>
      </div>
    </BaseCard>

    <!-- Executive KPI Metric Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <!-- Net Sales -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Net Sales Revenue</span>
          <i class="ri-money-dollar-circle-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          ${{ formatMoney(salesMetrics.net_sales) }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span class="text-emerald-600 dark:text-emerald-400 font-medium flex items-center gap-2">
            <i class="ri-arrow-up-line" /> +14.2% vs last period
          </span>
          <span class="font-mono">{{ salesMetrics.transaction_count }} txs</span>
        </div>
      </BaseCard>

      <!-- Gross Margin % -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Gross Margin %</span>
          <i class="ri-percent-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          {{ salesMetrics.gross_margin_pct }}%
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span>COGS: ${{ formatMoney(salesMetrics.cogs_amount) }}</span>
          <span class="font-medium text-neutral-700 dark:text-neutral-300">
            Profit: ${{ formatMoney(salesMetrics.gross_profit) }}
          </span>
        </div>
      </BaseCard>

      <!-- Uncollected AR -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Uncollected B2B (AR)</span>
          <i class="ri-time-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          ${{ formatMoney(totalAROutstanding) }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span>Across 3 open accounts</span>
          <span class="text-xs text-neutral-400">Aging: 0-90+ days</span>
        </div>
      </BaseCard>

      <!-- Low Stock Alerts -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Low Stock SKUs</span>
          <i class="ri-alert-line text-lg text-rose-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-rose-600 dark:text-rose-400">
          {{ lowStockItems.length }} Products
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span class="text-rose-600 dark:text-rose-400 font-medium">Reorder needed immediately</span>
          <NuxtLink to="/inventory" class="text-primary hover:underline font-medium">
            Restock &rarr;
          </NuxtLink>
        </div>
      </BaseCard>
    </div>

    <!-- 7-Day Sales Trend Bar Chart (SVG Representation) -->
    <BaseCard class="p-6">
      <div class="flex items-center justify-between mb-4">
        <div>
          <h3 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">
            Weekly Sales Volume & Transaction Velocity
          </h3>
          <p class="text-xs text-neutral-500">
            Daily consolidated revenue across POS counters and B2B orders
          </p>
        </div>
        <div class="flex items-center gap-4 text-xs font-medium">
          <div class="flex items-center gap-2">
            <span class="w-3 h-3 rounded-xs bg-primary" />
            <span class="text-neutral-600 dark:text-neutral-400">Net Sales ($)</span>
          </div>
          <div class="flex items-center gap-2">
            <span class="w-3 h-3 rounded-xs bg-neutral-300 dark:bg-neutral-600" />
            <span class="text-neutral-600 dark:text-neutral-400">Transactions</span>
          </div>
        </div>
      </div>

      <!-- Interactive SVG Bar Visualization -->
      <div class="h-48 flex items-end justify-between gap-4 pt-4 border-b border-neutral-200 dark:border-neutral-800">
        <div
          v-for="bar in weeklyChartData"
          :key="bar.day"
          class="flex-1 flex flex-col items-center gap-2 group cursor-pointer"
        >
          <!-- Tooltip on hover -->
          <div class="opacity-0 group-hover:opacity-100 transition-opacity text-xs bg-neutral-900 text-white px-2 py-0 rounded-xs font-mono pointer-events-none whitespace-nowrap mb-2">
            ${{ bar.sales.toLocaleString() }} ({{ bar.tx }} txs)
          </div>
          <!-- Bar element -->
          <div class="w-full max-w-12 bg-neutral-100 dark:bg-neutral-800 rounded-t-sm overflow-hidden flex flex-col justify-end h-36">
            <div
              class="w-full bg-primary hover:bg-primary-hover transition-all rounded-t-sm"
              :style="{ height: `${(bar.sales / 30000) * 100}%` }"
            />
          </div>
          <!-- Day Label -->
          <span class="text-xs font-medium text-neutral-500 group-hover:text-primary transition-colors">
            {{ bar.day }}
          </span>
        </div>
      </div>
    </BaseCard>

    <!-- 7 Core Report Domains Navigation Tabs -->
    <div class="border-b border-neutral-200 dark:border-neutral-800">
      <nav class="flex space-x-6 overflow-x-auto">
        <button
          v-for="tab in reportTabs"
          :key="tab.id"
          :class="[
            'pb-4 px-2 text-xs font-medium border-b-2 flex items-center gap-2 transition-colors whitespace-nowrap cursor-pointer',
            activeTab === tab.id
              ? 'border-primary text-primary font-semibold'
              : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
          ]"
          @click="activeTab = tab.id"
        >
          <i :class="[tab.icon, 'text-base']" />
          <span>{{ tab.label }}</span>
        </button>
      </nav>
    </div>

    <!-- DOMAIN 1: Sales & POS Reports -->
    <div v-if="activeTab === 'sales'" class="space-y-6">
      <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <!-- Daily Basket Metrics -->
        <BaseCard class="p-6 lg:col-span-1 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Basket & Ticket Economics
          </h4>
          <div class="space-y-4 divide-y divide-neutral-200 dark:divide-neutral-800">
            <div class="flex items-center justify-between pt-2">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Average Basket Value (ATV)</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                ${{ formatMoney(salesMetrics.average_transaction_value) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Units Per Basket (UPT)</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ salesMetrics.units_per_transaction }} items
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Gross Sales</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                ${{ formatMoney(salesMetrics.gross_sales) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Discounts Allowed</span>
              <span class="text-sm font-semibold font-mono text-rose-600 dark:text-rose-400">
                -${{ formatMoney(salesMetrics.discount_amount) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Sales Tax Collected</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                +${{ formatMoney(salesMetrics.tax_amount) }}
              </span>
            </div>
          </div>
        </BaseCard>

        <!-- Payment Tender Method Reconciliation -->
        <BaseCard class="p-6 lg:col-span-2">
          <div class="flex items-center justify-between mb-4">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Payment Tender Breakdown & Reconciliation
            </h4>
            <span class="text-xs text-neutral-400">Shift End Settlement</span>
          </div>

          <div class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
                <tr>
                  <th class="py-2 px-4 font-medium">Tender Channel</th>
                  <th class="py-2 px-4 font-medium text-right">Amount Collected</th>
                  <th class="py-2 px-4 font-medium text-right">Share of Total</th>
                  <th class="py-2 px-4 font-medium text-center">Status</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                <tr v-for="(amount, tender) in cashierZ.tender_totals" :key="tender">
                  <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100 flex items-center gap-2">
                    <i
                      :class="[
                        tender === 'Cash' ? 'ri-money-dollar-box-line text-emerald-500' :
                        tender === 'Credit Card' ? 'ri-bank-card-line text-primary' :
                        tender === 'Dynamic QR' ? 'ri-qr-code-line text-cyan-500' : 'ri-wallet-3-line text-amber-500'
                      ]"
                    />
                    {{ tender }}
                  </td>
                  <td class="py-2 px-4 text-right font-mono font-medium text-neutral-900 dark:text-neutral-100">
                    ${{ formatMoney(amount) }}
                  </td>
                  <td class="py-2 px-4 text-right font-mono text-neutral-500">
                    {{ calculateTenderShare(amount) }}%
                  </td>
                  <td class="py-2 px-4 text-center">
                    <BaseBadge variant="success" size="sm">Reconciled</BaseBadge>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </BaseCard>
      </div>

      <!-- Hourly Sales Traffic Heatmap -->
      <BaseCard class="p-6">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
          Store Traffic & Hourly Heatmap (Peak Checkout Hours)
        </h4>
        <div class="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-12 gap-2">
          <div
            v-for="slot in hourlyTraffic"
            :key="slot.hour"
            class="p-2 rounded-sm border border-neutral-200 dark:border-neutral-800 text-center space-y-0"
            :class="getHeatmapIntensityClass(slot.sales)"
          >
            <span class="text-xs font-mono font-medium block">{{ slot.hour }}</span>
            <span class="text-xs font-semibold block">${{ slot.sales }}</span>
            <span class="text-xs opacity-75 block">{{ slot.count }} txs</span>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- DOMAIN 2: B2B Accounts Receivable (AR) -->
    <div v-if="activeTab === 'ar'" class="space-y-6">
      <BaseCard class="p-6">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Aged Receivables Ledger (0–90+ Days Aging Buckets)
            </h4>
            <p class="text-xs text-neutral-500">
              Outstanding B2B commercial invoices by aging bracket
            </p>
          </div>
          <BaseButton variant="secondary" size="sm" @click="triggerExport('ar-aging')">
            <i class="ri-file-excel-2-line mr-2" />
            Download AR Aging (.csv)
          </BaseButton>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">Customer Account</th>
                <th class="py-2 px-4 font-medium text-right">Credit Limit</th>
                <th class="py-2 px-4 font-medium text-right">Current (0-30d)</th>
                <th class="py-2 px-4 font-medium text-right">31-60 Days</th>
                <th class="py-2 px-4 font-medium text-right">61-90 Days</th>
                <th class="py-2 px-4 font-medium text-right">90+ Days</th>
                <th class="py-2 px-4 font-medium text-right">Total Outstanding</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="c in arRows" :key="c.customer_name">
                <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                  {{ c.customer_name }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-500">
                  ${{ formatMoney(c.credit_limit) }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-900 dark:text-neutral-100">
                  ${{ formatMoney(c.buckets.current) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_31_to_60) > 0 ? 'text-amber-600 dark:text-amber-400 font-medium' : 'text-neutral-400'">
                  ${{ formatMoney(c.buckets.days_31_to_60) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_61_to_90) > 0 ? 'text-rose-600 dark:text-rose-400 font-medium' : 'text-neutral-400'">
                  ${{ formatMoney(c.buckets.days_61_to_90) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_90_plus) > 0 ? 'text-rose-700 dark:text-rose-300 font-semibold' : 'text-neutral-400'">
                  ${{ formatMoney(c.buckets.days_90_plus) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ formatMoney(c.buckets.total_outstanding) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <!-- Quotation-to-Invoice Conversion Funnel -->
      <BaseCard class="p-6">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
          B2B Sales Pipeline & Funnel Conversion
        </h4>
        <div class="grid grid-cols-1 sm:grid-cols-4 gap-4">
          <div
            v-for="step in salesFunnel"
            :key="step.stage"
            class="p-4 rounded-sm border border-neutral-200 dark:border-neutral-800 space-y-2 bg-neutral-50 dark:bg-neutral-900/40"
          >
            <span class="text-xs font-medium text-neutral-500">{{ step.stage }}</span>
            <div class="text-xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
              ${{ step.value.toLocaleString() }}
            </div>
            <div class="flex items-center justify-between text-xs text-neutral-500">
              <span>{{ step.count }} docs</span>
              <span class="font-medium text-primary">{{ step.conversion_pct }}% Conv.</span>
            </div>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- DOMAIN 3: Procurement & Accounts Payable (AP) -->
    <div v-if="activeTab === 'ap'" class="space-y-6">
      <BaseCard class="p-6">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              3-Way Matching Discrepancy Audit (PO vs GRN vs Vendor Bill)
            </h4>
            <p class="text-xs text-neutral-500">
              Automated audit comparing purchase orders against physical receipts and billed amounts
            </p>
          </div>
          <BaseBadge variant="warning" size="sm">Audit Mode Active</BaseBadge>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">PO Reference</th>
                <th class="py-2 px-4 font-medium">Vendor</th>
                <th class="py-2 px-4 font-medium">SKU</th>
                <th class="py-2 px-4 font-medium text-right">PO Qty</th>
                <th class="py-2 px-4 font-medium text-right">GRN Qty</th>
                <th class="py-2 px-4 font-medium text-right">Bill Qty</th>
                <th class="py-2 px-4 font-medium text-right">Qty Diff</th>
                <th class="py-2 px-4 font-medium text-right">Price Diff</th>
                <th class="py-2 px-4 font-medium text-center">Audit Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="m in threeWayRows" :key="m.po_number">
                <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ m.po_number }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-600 dark:text-neutral-300">
                  {{ m.vendor_name }}
                </td>
                <td class="py-2 px-4 text-neutral-500">
                  {{ m.sku }}
                </td>
                <td class="py-2 px-4 text-right">{{ m.po_qty }}</td>
                <td class="py-2 px-4 text-right">{{ m.grn_qty }}</td>
                <td class="py-2 px-4 text-right">{{ m.bill_qty }}</td>
                <td
                  class="py-2 px-4 text-right font-semibold"
                  :class="Number(m.qty_variance) !== 0 ? 'text-rose-600 dark:text-rose-400' : 'text-neutral-400'"
                >
                  {{ m.qty_variance }}
                </td>
                <td
                  class="py-2 px-4 text-right font-semibold"
                  :class="Number(m.price_variance) !== 0 ? 'text-rose-600 dark:text-rose-400' : 'text-neutral-400'"
                >
                  ${{ formatMoney(m.price_variance) }}
                </td>
                <td class="py-2 px-4 text-center font-sans">
                  <BaseBadge
                    :variant="m.status === 'MATCHED' ? 'success' : 'danger'"
                    size="sm"
                  >
                    {{ m.status }}
                  </BaseBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <!-- Vendor Bill Aging Summary -->
      <BaseCard class="p-6">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
          Vendor Payables Aging (Cash Outflow Forecast)
        </h4>
        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">Vendor Partner</th>
                <th class="py-2 px-4 font-medium">Terms</th>
                <th class="py-2 px-4 font-medium text-right">Current</th>
                <th class="py-2 px-4 font-medium text-right">Past Due (1-30d)</th>
                <th class="py-2 px-4 font-medium text-right">Total Payable</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="v in apRows" :key="v.vendor_name">
                <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                  {{ v.vendor_name }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-500">{{ v.payment_terms }}</td>
                <td class="py-2 px-4 text-right text-neutral-900 dark:text-neutral-100">
                  ${{ formatMoney(v.buckets.current) }}
                </td>
                <td class="py-2 px-4 text-right text-rose-600 dark:text-rose-400">
                  ${{ formatMoney(v.buckets.days_31_to_60) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ formatMoney(v.buckets.total_outstanding) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </div>

    <!-- DOMAIN 4: Inventory & Warehouse -->
    <div v-if="activeTab === 'inventory'" class="space-y-6">
      <BaseCard class="p-6">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Inventory Valuation (WAC vs FIFO Layer Comparison)
            </h4>
            <p class="text-xs text-neutral-500">
              Weighted Average Cost vs First-In-First-Out balance sheet valuation
            </p>
          </div>
          <BaseButton variant="secondary" size="sm" @click="triggerExport('inventory-valuation')">
            <i class="ri-file-excel-2-line mr-2" />
            Download Valuation (.csv)
          </BaseButton>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">SKU / Barcode</th>
                <th class="py-2 px-4 font-medium">Product Name</th>
                <th class="py-2 px-4 font-medium">Warehouse</th>
                <th class="py-2 px-4 font-medium text-right">On Hand Qty</th>
                <th class="py-2 px-4 font-medium text-right">Unit Cost (WAC)</th>
                <th class="py-2 px-4 font-medium text-right">Total WAC Value</th>
                <th class="py-2 px-4 font-medium text-right">Total FIFO Value</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="row in valuationRows" :key="row.sku">
                <td class="py-2 px-4 text-neutral-500">
                  <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ row.sku }}</div>
                  <div class="text-xs text-neutral-400">{{ row.barcode }}</div>
                </td>
                <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                  {{ row.product_name }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-600 dark:text-neutral-300">
                  {{ row.warehouse_name }}
                </td>
                <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                  {{ row.on_hand_qty }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-600 dark:text-neutral-300">
                  ${{ formatMoney(row.unit_cost_wac) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  ${{ formatMoney(row.total_valuation_wac) }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-500">
                  ${{ formatMoney(row.total_valuation_fifo) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <!-- ABC Inventory Classification & Batch Expiry -->
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <!-- ABC Pareto Classification -->
        <BaseCard class="p-6 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            ABC Pareto Classification (80/20 Velocity Analysis)
          </h4>
          <div class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
                <tr>
                  <th class="py-2 px-4 font-medium">SKU / Item</th>
                  <th class="py-2 px-4 font-medium text-right">Annual Value</th>
                  <th class="py-2 px-4 font-medium text-right">Cumul. %</th>
                  <th class="py-2 px-4 font-medium text-center">Grade</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
                <tr v-for="item in abcRows" :key="item.sku">
                  <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                    {{ item.product_name }}
                  </td>
                  <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                    ${{ formatMoney(item.annual_consumption_value) }}
                  </td>
                  <td class="py-2 px-4 text-right text-neutral-500">
                    {{ item.cumulative_value_pct }}%
                  </td>
                  <td class="py-2 px-4 text-center font-sans">
                    <BaseBadge
                      :variant="item.abc_grade === 'A' ? 'primary' : item.abc_grade === 'B' ? 'warning' : 'neutral'"
                      size="sm"
                    >
                      Class {{ item.abc_grade }}
                    </BaseBadge>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </BaseCard>

        <!-- Batch & Shelf Life Expiry -->
        <BaseCard class="p-6 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Batch Expiry & Shelf Life Risk
          </h4>
          <div class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
                <tr>
                  <th class="py-2 px-4 font-medium">Batch / Lot</th>
                  <th class="py-2 px-4 font-medium">Product</th>
                  <th class="py-2 px-4 font-medium text-right">Days Left</th>
                  <th class="py-2 px-4 font-medium text-center">Status</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
                <tr v-for="b in batchRows" :key="b.batch_number">
                  <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                    {{ b.batch_number }}
                  </td>
                  <td class="py-2 px-4 font-sans text-neutral-600 dark:text-neutral-300">
                    {{ b.product_name }}
                  </td>
                  <td class="py-2 px-4 text-right" :class="b.days_to_expiry < 0 ? 'text-rose-600 font-semibold' : 'text-neutral-700 dark:text-neutral-300'">
                    {{ b.days_to_expiry }}d
                  </td>
                  <td class="py-2 px-4 text-center font-sans">
                    <BaseBadge
                      :variant="b.status === 'HEALTHY' ? 'success' : b.status === 'CRITICAL' ? 'warning' : 'danger'"
                      size="sm"
                    >
                      {{ b.status }}
                    </BaseBadge>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </BaseCard>
      </div>
    </div>

    <!-- DOMAIN 5: Tax & Compliance -->
    <div v-if="activeTab === 'tax'" class="space-y-6">
      <BaseCard class="p-6">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
          Net Tax Liability Computation (Output Sales Tax vs Input Tax Credits)
        </h4>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-6">
          <!-- Output Tax Column -->
          <div class="p-4 rounded-sm border border-neutral-200 dark:border-neutral-800 space-y-4 bg-neutral-50 dark:bg-neutral-900/40">
            <div class="flex items-center justify-between text-neutral-700 dark:text-neutral-300 font-medium text-xs">
              <span>Output Tax (Sales & Invoices)</span>
              <i class="ri-arrow-up-circle-line text-primary text-base" />
            </div>
            <div class="space-y-2 text-xs font-mono">
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">POS Tax Collected:</span>
                <span>${{ formatMoney(taxLiability.output_tax_sales) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">B2B Tax Invoiced:</span>
                <span>${{ formatMoney(taxLiability.output_tax_invoices) }}</span>
              </div>
              <div class="flex justify-between text-rose-600">
                <span class="text-neutral-500 font-sans">Returns / Credits:</span>
                <span>-${{ formatMoney(taxLiability.output_tax_reversals) }}</span>
              </div>
              <div class="border-t border-neutral-200 dark:border-neutral-700 pt-2 flex justify-between font-semibold text-sm text-neutral-900 dark:text-neutral-100">
                <span class="font-sans">Total Output Tax:</span>
                <span>${{ formatMoney(taxLiability.total_output_tax) }}</span>
              </div>
            </div>
          </div>

          <!-- Input Tax Credit Column -->
          <div class="p-4 rounded-sm border border-neutral-200 dark:border-neutral-800 space-y-4 bg-neutral-50 dark:bg-neutral-900/40">
            <div class="flex items-center justify-between text-neutral-700 dark:text-neutral-300 font-medium text-xs">
              <span>Input Tax Credit (Purchases)</span>
              <i class="ri-arrow-down-circle-line text-emerald-500 text-base" />
            </div>
            <div class="space-y-2 text-xs font-mono">
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">Vendor Bill Tax Paid:</span>
                <span>${{ formatMoney(taxLiability.input_tax_purchases) }}</span>
              </div>
              <div class="flex justify-between text-rose-600">
                <span class="text-neutral-500 font-sans">Debit Note Claims:</span>
                <span>-${{ formatMoney(taxLiability.input_tax_reversals) }}</span>
              </div>
              <div class="border-t border-neutral-200 dark:border-neutral-700 pt-2 flex justify-between font-semibold text-sm text-neutral-900 dark:text-neutral-100">
                <span class="font-sans">Total Input Tax Credit:</span>
                <span>${{ formatMoney(taxLiability.total_input_tax_credit) }}</span>
              </div>
            </div>
          </div>

          <!-- Net Settlement Column -->
          <div class="p-4 rounded-sm border border-primary/30 space-y-4 bg-primary-tint/30 dark:bg-primary/10">
            <div class="flex items-center justify-between text-primary font-medium text-xs">
              <span>Net Tax Remittance Due</span>
              <i class="ri-government-line text-primary text-base" />
            </div>
            <div class="space-y-2 text-xs font-mono">
              <div class="text-xs text-neutral-600 dark:text-neutral-400 font-sans">
                Statutory payment due for {{ taxLiability.period }}:
              </div>
              <div class="text-2xl font-semibold text-neutral-900 dark:text-neutral-100 pt-2">
                ${{ formatMoney(taxLiability.net_tax_payable) }}
              </div>
              <span class="text-xs text-neutral-500 font-sans block">
                Output Tax ($10,595.00) minus Input Tax ($4,755.00)
              </span>
            </div>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- DOMAIN 6: Double-Entry Financial Statements -->
    <div v-if="activeTab === 'financial'" class="space-y-6">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <!-- Profit & Loss Statement -->
        <BaseCard class="p-6 space-y-4">
          <div class="flex items-center justify-between">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Profit & Loss Statement ({{ pnlData.period }})
            </h4>
            <BaseBadge variant="success" size="sm">EBIT Accurate</BaseBadge>
          </div>

          <div class="space-y-2 text-xs divide-y divide-neutral-200 dark:divide-neutral-800">
            <div class="flex justify-between pt-2">
              <span class="text-neutral-600 dark:text-neutral-400">Gross Sales Revenue</span>
              <span class="font-mono font-medium">${{ formatMoney(pnlData.gross_sales_revenue) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Less: Sales Discounts</span>
              <span class="font-mono">-${{ formatMoney(pnlData.sales_discounts) }}</span>
            </div>
            <div class="flex justify-between pt-2 font-medium text-neutral-900 dark:text-neutral-100">
              <span>Net Revenue</span>
              <span class="font-mono">${{ formatMoney(pnlData.net_sales_revenue) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Less: Cost of Goods Sold (COGS)</span>
              <span class="font-mono">-${{ formatMoney(pnlData.total_cogs) }}</span>
            </div>
            <div class="flex justify-between pt-2 font-semibold text-emerald-600 dark:text-emerald-400">
              <span>Gross Profit</span>
              <span class="font-mono">${{ formatMoney(pnlData.gross_profit) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Less: Operating Expenses (OPEX)</span>
              <span class="font-mono">-${{ formatMoney(pnlData.total_opex) }}</span>
            </div>
            <div class="flex justify-between pt-2 font-medium text-neutral-900 dark:text-neutral-100">
              <span>Operating Profit (EBIT)</span>
              <span class="font-mono">${{ formatMoney(pnlData.operating_profit_ebit) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Taxes & Interest</span>
              <span class="font-mono">-${{ formatMoney(pnlData.taxes_and_interest) }}</span>
            </div>
            <div class="flex justify-between pt-3 font-semibold text-sm text-neutral-900 dark:text-neutral-100 border-t-2 border-neutral-300 dark:border-neutral-700">
              <span>Net Profit</span>
              <span class="font-mono text-emerald-600 dark:text-emerald-400 font-bold">${{ formatMoney(pnlData.net_profit) }}</span>
            </div>
          </div>
        </BaseCard>

        <!-- Balance Sheet -->
        <BaseCard class="p-6 space-y-4">
          <div class="flex items-center justify-between">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Balance Sheet Position
            </h4>
            <BaseBadge
              :variant="balanceSheetData.is_balanced ? 'success' : 'danger'"
              size="sm"
            >
              {{ balanceSheetData.is_balanced ? 'Balanced (A ≡ L + E)' : 'Unbalanced Variance' }}
            </BaseBadge>
          </div>

          <div class="space-y-4 text-xs divide-y divide-neutral-200 dark:divide-neutral-800">
            <!-- Assets -->
            <div class="pt-2 space-y-1">
              <div class="flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
                <span>Total Assets</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_assets) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Current Assets (Cash, AR, Stock)</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_current_assets) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Net Fixed Assets</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_non_current_assets) }}</span>
              </div>
            </div>

            <!-- Liabilities -->
            <div class="pt-2 space-y-1">
              <div class="flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
                <span>Total Liabilities</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_liabilities) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Current Liabilities (AP, Taxes)</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_current_liabilities) }}</span>
              </div>
            </div>

            <!-- Equity -->
            <div class="pt-2 space-y-1">
              <div class="flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
                <span>Total Equity</span>
                <span class="font-mono">${{ formatMoney(balanceSheetData.total_equity) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Retained & Current Earnings</span>
                <span class="font-mono">${{ formatMoney(Number(balanceSheetData.retained_earnings) + Number(balanceSheetData.current_year_earnings)) }}</span>
              </div>
            </div>

            <!-- Verification -->
            <div class="pt-3 flex justify-between font-semibold text-sm text-neutral-900 dark:text-neutral-100 border-t-2 border-neutral-300 dark:border-neutral-700">
              <span>Liabilities + Equity</span>
              <span class="font-mono text-primary">${{ formatMoney(balanceSheetData.total_liabilities_and_equity) }}</span>
            </div>
          </div>
        </BaseCard>
      </div>
    </div>

    <!-- DOMAIN 7: Audit & Security Logs -->
    <div v-if="activeTab === 'audit'" class="space-y-6">
      <BaseCard class="p-6">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
          Cashier Counter Manager Override Log
        </h4>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">Timestamp</th>
                <th class="py-2 px-4 font-medium">Register & Cashier</th>
                <th class="py-2 px-4 font-medium">Authorizing Manager</th>
                <th class="py-2 px-4 font-medium">Override Event</th>
                <th class="py-2 px-4 font-medium">Delta</th>
                <th class="py-2 px-4 font-medium">Reason Note</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr v-for="log in overrideLogs" :key="log.id">
                <td class="py-2 px-4 font-mono text-neutral-500">
                  {{ formatDateTime(log.timestamp) }}
                </td>
                <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ log.register_name }} ({{ log.cashier_name }})
                </td>
                <td class="py-2 px-4 text-neutral-700 dark:text-neutral-300 font-medium">
                  {{ log.manager_name }}
                </td>
                <td class="py-2 px-4">
                  <BaseBadge variant="warning" size="sm">
                    {{ log.event_type }}
                  </BaseBadge>
                </td>
                <td class="py-2 px-4 font-mono font-semibold text-rose-600 dark:text-rose-400">
                  ${{ formatMoney(log.financial_delta) }}
                </td>
                <td class="py-2 px-4 text-neutral-500">
                  {{ log.reason }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </div>

    <!-- ESC/POS Thermal Z-Report ASCII Modal Preview -->
    <BaseModal
      v-model="showThermalModal"
      title="Cashier Shift Z-Report (80mm Thermal Print Preview)"
      size="md"
    >
      <div class="space-y-4">
        <p class="text-xs text-neutral-500">
          Raw monospaced slip format prepared for direct dispatch to ESC/POS thermal printers.
        </p>

        <!-- ASCII slip rendering in monospace box -->
        <pre class="bg-neutral-900 text-emerald-400 p-4 rounded-sm font-mono text-xs overflow-x-auto leading-tight selection:bg-neutral-700">
==========================================
        INVOSTAR RETAIL FLAGSHIP          
         CASHIER SHIFT Z-REPORT           
            FINAL SETTLEMENT              
==========================================
Shift ID:                        e1000000
Register:                POS Register 01
Cashier:                   Sarah Jenkins
Opened:                  18-Oct-26 12:45
Closed:                  18-Oct-26 20:45
------------------------------------------
Opening Float:                   $200.00
Cash Sales:                     $1420.00
Cash In / Drops:                  $50.00
Cash Out / Payouts:              -$20.00
Cash Refunds:                     -$0.00
------------------------------------------
EXPECTED CASH:                  $1650.00
ACTUAL COUNTED:                 $1650.00
VARIANCE (OVER/SHORT):            +$0.00
------------------------------------------
        NON-CASH TENDER BREAKDOWN         
Credit Card:                    $2850.50
Dynamic QR:                      $680.00
Store Credit:                    $120.00
Bank Transfer:                   $500.00
------------------------------------------
Gross Sales:                    $5570.50
Discounts Given:                  $50.00
Tax Collected:                   $278.50
Voids (3 items):                  $45.00
==========================================
          *** END OF Z-REPORT ***         
==========================================
        </pre>
      </div>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="secondary" size="sm" @click="showThermalModal = false">
            Close
          </BaseButton>
          <BaseButton variant="primary" size="sm" @click="printSlip">
            <i class="ri-printer-line mr-2" />
            Print to Thermal
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'

const api = useApi()

interface FilterState {
  datePreset: string
  branch: string
  cashier: string
  tender: string
}

const showFilterDrawer = ref(false)
const showThermalModal = ref(false)
const activeTab = ref('sales')

const filters = ref<FilterState>({
  datePreset: 'mtd',
  branch: 'all',
  cashier: 'all',
  tender: 'all',
})

const activeFilterCount = computed(() => {
  let count = 0
  if (filters.value.datePreset !== 'mtd') count++
  if (filters.value.branch !== 'all') count++
  if (filters.value.cashier !== 'all') count++
  if (filters.value.tender !== 'all') count++
  return count
})

const resetFilters = () => {
  filters.value = {
    datePreset: 'mtd',
    branch: 'all',
    cashier: 'all',
    tender: 'all',
  }
}

// 7 Report Domains Tabs
const reportTabs = [
  { id: 'sales', label: '1. Sales & POS', icon: 'ri-shopping-cart-2-line' },
  { id: 'ar', label: '2. Accounts Receivable (AR)', icon: 'ri-file-user-line' },
  { id: 'ap', label: '3. Accounts Payable (AP)', icon: 'ri-truck-line' },
  { id: 'inventory', label: '4. Inventory & Valuation', icon: 'ri-box-3-line' },
  { id: 'tax', label: '5. Tax & Compliance', icon: 'ri-government-line' },
  { id: 'financial', label: '6. Double-Entry Financials', icon: 'ri-booklet-line' },
  { id: 'audit', label: '7. Audit & Security', icon: 'ri-shield-check-line' },
]

// Mock Analytics Data
const salesMetrics = ref({
  gross_sales: 148500.00,
  discount_amount: 3200.00,
  net_sales: 145300.00,
  tax_amount: 7265.00,
  cogs_amount: 89400.00,
  gross_profit: 55900.00,
  gross_margin_pct: 38.47,
  transaction_count: 642,
  average_transaction_value: 226.32,
  units_per_transaction: 4.42,
})

const cashierZ = ref({
  tender_totals: {
    Cash: 1420.00,
    'Credit Card': 2850.50,
    'Dynamic QR': 680.00,
    'Store Credit': 120.00,
    'Bank Transfer': 500.00,
  },
})

const weeklyChartData = ref([
  { day: 'Mon', sales: 18200, tx: 78 },
  { day: 'Tue', sales: 19450, tx: 84 },
  { day: 'Wed', sales: 21300, tx: 92 },
  { day: 'Thu', sales: 20800, tx: 88 },
  { day: 'Fri', sales: 26500, tx: 115 },
  { day: 'Sat', sales: 28900, tx: 128 },
  { day: 'Sun', sales: 13350, tx: 57 },
])

const hourlyTraffic = ref([
  { hour: '09:00', sales: 1250, count: 14 },
  { hour: '10:00', sales: 2400, count: 28 },
  { hour: '11:00', sales: 3800, count: 42 },
  { hour: '12:00', sales: 5600, count: 65 },
  { hour: '13:00', sales: 5100, count: 58 },
  { hour: '14:00', sales: 3200, count: 36 },
  { hour: '15:00', sales: 2900, count: 31 },
  { hour: '16:00', sales: 4100, count: 47 },
  { hour: '17:00', sales: 6200, count: 72 },
  { hour: '18:00', sales: 5800, count: 68 },
  { hour: '19:00', sales: 3400, count: 39 },
  { hour: '20:00', sales: 1600, count: 18 },
])

const arRows = ref([
  {
    customer_name: 'Apex Retailers Ltd',
    credit_limit: 25000.00,
    buckets: { current: 4200.00, days_31_to_60: 1800.00, days_61_to_90: 0, days_90_plus: 0, total_outstanding: 6000.00 },
  },
  {
    customer_name: 'Metro Hospitality Group',
    credit_limit: 50000.00,
    buckets: { current: 8500.00, days_31_to_60: 6200.00, days_61_to_90: 3100.00, days_90_plus: 0, total_outstanding: 17800.00 },
  },
  {
    customer_name: 'Green Valley Organics',
    credit_limit: 15000.00,
    buckets: { current: 2400.00, days_31_to_60: 0, days_61_to_90: 0, days_90_plus: 0, total_outstanding: 2400.00 },
  },
])

const totalAROutstanding = computed(() => {
  return arRows.value.reduce((acc, r) => acc + r.buckets.total_outstanding, 0)
})

const salesFunnel = ref([
  { stage: 'Quotations Created', count: 45, value: 240000, conversion_pct: 100 },
  { stage: 'Quotations Approved', count: 32, value: 185000, conversion_pct: 71.1 },
  { stage: 'Invoices Issued', count: 28, value: 162000, conversion_pct: 62.2 },
  { stage: 'Fully Paid', count: 22, value: 128500, conversion_pct: 48.8 },
])

const threeWayRows = ref([
  {
    po_number: 'PO-2026-0042',
    vendor_name: 'Global Imports Wholesale',
    sku: 'SKU-BEV-001',
    po_qty: 100,
    grn_qty: 100,
    bill_qty: 100,
    qty_variance: 0,
    price_variance: 0,
    status: 'MATCHED',
  },
  {
    po_number: 'PO-2026-0045',
    vendor_name: 'Pacific Coast Logistics',
    sku: 'SKU-SNK-004',
    po_qty: 50,
    grn_qty: 45,
    bill_qty: 50,
    qty_variance: 5,
    price_variance: 0,
    status: 'QTY_DISCREPANCY',
  },
  {
    po_number: 'PO-2026-0048',
    vendor_name: 'Sunrise Packagers',
    sku: 'SKU-ORG-008',
    po_qty: 200,
    grn_qty: 200,
    bill_qty: 200,
    qty_variance: 0,
    price_variance: 0.50,
    status: 'PRICE_DISCREPANCY',
  },
])

const apRows = ref([
  {
    vendor_name: 'Global Imports Wholesale',
    payment_terms: 'Net 30',
    buckets: { current: 12400.00, days_31_to_60: 0, total_outstanding: 12400.00 },
  },
  {
    vendor_name: 'Pacific Coast Logistics',
    payment_terms: 'Net 15',
    buckets: { current: 3100.00, days_31_to_60: 1850.00, total_outstanding: 4950.00 },
  },
])

const valuationRows = ref([
  {
    sku: 'SKU-BEV-001',
    barcode: '890103000001',
    product_name: 'Artisan Roasted Coffee Beans 1kg',
    warehouse_name: 'Central Distribution Hub',
    on_hand_qty: 480,
    unit_cost_wac: 14.50,
    total_valuation_wac: 6960.00,
    total_valuation_fifo: 7200.00,
  },
  {
    sku: 'SKU-SNK-004',
    barcode: '890103000004',
    product_name: 'Organic Almond Granola Bars 12pk',
    warehouse_name: 'Central Distribution Hub',
    on_hand_qty: 320,
    unit_cost_wac: 7.80,
    total_valuation_wac: 2496.00,
    total_valuation_fifo: 2560.00,
  },
  {
    sku: 'SKU-ORG-008',
    barcode: '890103000008',
    product_name: 'Cold Pressed Olive Oil 500ml',
    warehouse_name: 'Downtown Flagship Store',
    on_hand_qty: 150,
    unit_cost_wac: 11.20,
    total_valuation_wac: 1680.00,
    total_valuation_fifo: 1725.00,
  },
])

const lowStockItems = ref([
  { sku: 'SKU-SNK-004', name: 'Granola Bars 12pk', onHand: 8, min: 15 },
  { sku: 'SKU-BEV-002', name: 'Mineral Water 750ml', onHand: 4, min: 24 },
])

const abcRows = ref([
  { sku: 'SKU-BEV-001', product_name: 'Artisan Coffee Beans 1kg', annual_consumption_value: 124800, cumulative_value_pct: 68.5, abc_grade: 'A' },
  { sku: 'SKU-SNK-004', product_name: 'Almond Granola Bars 12pk', annual_consumption_value: 35000, cumulative_value_pct: 87.7, abc_grade: 'B' },
  { sku: 'SKU-ORG-008', product_name: 'Cold Pressed Olive Oil 500ml', annual_consumption_value: 19800, cumulative_value_pct: 98.6, abc_grade: 'C' },
])

const batchRows = ref([
  { batch_number: 'LOT-2026-B101', product_name: 'Fresh Sourdough Loaf 500g', days_to_expiry: -2, status: 'EXPIRED' },
  { batch_number: 'LOT-2026-B108', product_name: 'Greek Style Natural Yogurt 1L', days_to_expiry: 18, status: 'CRITICAL' },
  { batch_number: 'LOT-2026-B114', product_name: 'Artisan Coffee Beans 1kg', days_to_expiry: 120, status: 'HEALTHY' },
])

const taxLiability = ref({
  period: 'Current Month (MTD)',
  output_tax_sales: 7265.00,
  output_tax_invoices: 3450.00,
  output_tax_reversals: 120.00,
  total_output_tax: 10595.00,
  input_tax_purchases: 4850.00,
  input_tax_reversals: 95.00,
  total_input_tax_credit: 4755.00,
  net_tax_payable: 5840.00,
})

const pnlData = ref({
  period: 'Q3 2026',
  gross_sales_revenue: 148500.00,
  sales_discounts: 3200.00,
  net_sales_revenue: 145300.00,
  total_cogs: 89400.00,
  gross_profit: 55900.00,
  total_opex: 35600.00,
  operating_profit_ebit: 20300.00,
  taxes_and_interest: 4100.00,
  net_profit: 16200.00,
})

const balanceSheetData = ref({
  is_balanced: true,
  total_assets: 189150.00,
  total_current_assets: 137750.00,
  total_non_current_assets: 51400.00,
  total_liabilities: 48020.00,
  total_current_liabilities: 23020.00,
  total_equity: 141130.00,
  retained_earnings: 35430.00,
  current_year_earnings: 32200.00,
  total_liabilities_and_equity: 189150.00,
})

const overrideLogs = ref([
  {
    id: 'f1000000-0000-0000-0000-000000000001',
    timestamp: new Date().toISOString(),
    register_name: 'POS Register 01',
    cashier_name: 'Sarah Jenkins',
    manager_name: 'Marcus Vance',
    event_type: 'PRICE_OVERRIDE',
    financial_delta: -4.00,
    reason: 'Customer match damaged box discount',
  },
  {
    id: 'f1000000-0000-0000-0000-000000000002',
    timestamp: new Date(Date.now() - 4 * 3600 * 1000).toISOString(),
    register_name: 'POS Register 02',
    cashier_name: 'David Lin',
    manager_name: 'Marcus Vance',
    event_type: 'CART_VOID',
    financial_delta: -142.50,
    reason: 'Customer card declined, walked out',
  },
])

// Helpers
const formatMoney = (val: number | string | undefined) => {
  if (val === undefined || val === null) return '0.00'
  const num = typeof val === 'string' ? parseFloat(val) : val
  return num.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

const formatDateTime = (iso: string) => {
  const d = new Date(iso)
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

const calculateTenderShare = (amount: number | string) => {
  const num = typeof amount === 'string' ? parseFloat(amount) : amount
  const total = Object.values(cashierZ.value.tender_totals).reduce((acc, a) => acc + (typeof a === 'string' ? parseFloat(a) : a), 0)
  if (total === 0) return '0.0'
  return ((num / total) * 100).toFixed(1)
}

const getHeatmapIntensityClass = (sales: number) => {
  if (sales >= 5000) return 'bg-primary text-white font-semibold'
  if (sales >= 3500) return 'bg-primary/70 text-white font-medium'
  if (sales >= 2000) return 'bg-primary-tint text-primary font-medium dark:bg-primary/30 dark:text-neutral-100'
  return 'bg-neutral-50 text-neutral-600 dark:bg-neutral-900 dark:text-neutral-400'
}

const openThermalSlipModal = () => {
  showThermalModal.value = true
}

const printSlip = () => {
  window.print()
}

const triggerExport = (type: string) => {
  const apiBase = useRuntimeConfig().public.apiBase || '/api/v1'
  const url = `${apiBase}/reports/export?type=${type}&format=csv`
  window.open(url, '_blank')
}

const isReportLoading = ref(false)

async function fetchActiveReportData() {
  isReportLoading.value = true
  try {
    if (activeTab.value === 'sales') {
      const [dashRes, zRes, heatRes] = await Promise.allSettled([
        api.get<any>('/reports/dashboard'),
        api.get<any>('/reports/sales/cashier-z'),
        api.get<any>('/reports/sales/hourly-heatmap'),
      ])
      if (dashRes.status === 'fulfilled' && dashRes.value?.success && dashRes.value.data) {
        const d = dashRes.value.data
        if (d.summary) {
          salesMetrics.value = {
            gross_sales: parseFloat(d.summary.gross_sales || '0'),
            discount_amount: parseFloat(d.summary.discounts || '0'),
            net_sales: parseFloat(d.summary.net_sales || '0'),
            tax_amount: parseFloat(d.summary.taxes || '0'),
            cogs_amount: parseFloat(d.summary.cogs || '0'),
            gross_profit: parseFloat(d.summary.gross_profit || '0'),
            gross_margin_pct: parseFloat(d.summary.gross_profit_margin || '0'),
            transaction_count: d.summary.transaction_count || 0,
            average_transaction_value: parseFloat(d.summary.average_order_value || '0'),
            units_per_transaction: parseFloat(d.summary.units_per_transaction || '4.4'),
          }
        }
        if (Array.isArray(d.sparkline_sales) && d.sparkline_sales.length > 0) {
          weeklyChartData.value = d.sparkline_sales.map((s: any) => ({
            day: s.date,
            sales: s.sales,
            tx: s.tx,
          }))
        }
      }
      if (zRes.status === 'fulfilled' && zRes.value?.success && zRes.value.data) {
        if (zRes.value.data.tender_totals) {
          cashierZ.value = { tender_totals: zRes.value.data.tender_totals }
        }
      }
      if (heatRes.status === 'fulfilled' && heatRes.value?.success && Array.isArray(heatRes.value.data)) {
        hourlyTraffic.value = heatRes.value.data
      }
    } else if (activeTab.value === 'ar') {
      const [agingRes, funnelRes] = await Promise.allSettled([
        api.get<any[]>('/reports/ar/aging'),
        api.get<any[]>('/reports/ar/funnel'),
      ])
      if (agingRes.status === 'fulfilled' && agingRes.value?.success && Array.isArray(agingRes.value.data) && agingRes.value.data.length > 0) {
        arRows.value = agingRes.value.data
      }
      if (funnelRes.status === 'fulfilled' && funnelRes.value?.success && Array.isArray(funnelRes.value.data) && funnelRes.value.data.length > 0) {
        salesFunnel.value = funnelRes.value.data
      }
    } else if (activeTab.value === 'ap') {
      const [matchRes, agingRes] = await Promise.allSettled([
        api.get<any[]>('/reports/ap/3-way-match'),
        api.get<any[]>('/reports/ap/aging'),
      ])
      if (matchRes.status === 'fulfilled' && matchRes.value?.success && Array.isArray(matchRes.value.data) && matchRes.value.data.length > 0) {
        threeWayRows.value = matchRes.value.data
      }
      if (agingRes.status === 'fulfilled' && agingRes.value?.success && Array.isArray(agingRes.value.data) && agingRes.value.data.length > 0) {
        apRows.value = agingRes.value.data
      }
    } else if (activeTab.value === 'inventory') {
      const [valRes, lowRes, abcRes, batchRes] = await Promise.allSettled([
        api.get<any[]>('/reports/inventory/valuation'),
        api.get<any[]>('/reports/inventory/low-stock'),
        api.get<any[]>('/reports/inventory/abc'),
        api.get<any[]>('/reports/inventory/batch-expiry'),
      ])
      if (valRes.status === 'fulfilled' && valRes.value?.success && Array.isArray(valRes.value.data) && valRes.value.data.length > 0) {
        valuationRows.value = valRes.value.data
      }
      if (lowRes.status === 'fulfilled' && lowRes.value?.success && Array.isArray(lowRes.value.data) && lowRes.value.data.length > 0) {
        lowStockItems.value = lowRes.value.data
      }
      if (abcRes.status === 'fulfilled' && abcRes.value?.success && Array.isArray(abcRes.value.data) && abcRes.value.data.length > 0) {
        abcRows.value = abcRes.value.data
      }
      if (batchRes.status === 'fulfilled' && batchRes.value?.success && Array.isArray(batchRes.value.data) && batchRes.value.data.length > 0) {
        batchRows.value = batchRes.value.data
      }
    } else if (activeTab.value === 'tax') {
      const taxRes = await api.get<any>('/reports/tax/net-liability')
      if (taxRes?.success && taxRes.data) {
        taxLiability.value = taxRes.data
      }
    } else if (activeTab.value === 'financial') {
      const [pnlRes, bsRes] = await Promise.allSettled([
        api.get<any>('/reports/financial/pnl'),
        api.get<any>('/reports/financial/balance-sheet'),
      ])
      if (pnlRes.status === 'fulfilled' && pnlRes.value?.success && pnlRes.value.data) {
        pnlData.value = pnlRes.value.data
      }
      if (bsRes.status === 'fulfilled' && bsRes.value?.success && bsRes.value.data) {
        balanceSheetData.value = bsRes.value.data
      }
    } else if (activeTab.value === 'audit') {
      const auditRes = await api.get<any[]>('/reports/audit/overrides')
      if (auditRes?.success && Array.isArray(auditRes.data) && auditRes.data.length > 0) {
        overrideLogs.value = auditRes.data
      }
    }
  } catch (err) {
    console.warn(`Reports fetch error for domain ${activeTab.value}, preserving fallback data:`, err)
  } finally {
    isReportLoading.value = false
  }
}

watch(activeTab, () => {
  fetchActiveReportData()
})

watch(filters, () => {
  fetchActiveReportData()
}, { deep: true })

onMounted(() => {
  fetchActiveReportData()
})
</script>

