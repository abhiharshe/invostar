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
            @click="exportReport('sales-summary')"
          >
            <i class="ri-download-2-line mr-2" />
            Export Sales Summary
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Executive KPI Metric Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <!-- Net Sales -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Net Sales Revenue</span>
          <i class="ri-wallet-3-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ summary ? money(summary.net_sales) : '—' }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span>All time</span>
          <span v-if="summary" class="font-mono">{{ summary.transaction_count }} txs</span>
        </div>
      </BaseCard>

      <!-- Gross Margin % -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Gross Margin %</span>
          <i class="ri-percent-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          {{ marginLabel }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <template v-if="summary && hasCost">
            <span>COGS: {{ money(summary.cogs_amount) }}</span>
            <span class="font-medium text-neutral-700 dark:text-neutral-300">
              Profit: {{ money(summary.gross_profit) }}
            </span>
          </template>
          <span v-else>No cost of sales posted yet</span>
        </div>
      </BaseCard>

      <!-- Uncollected AR -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Uncollected B2B (AR)</span>
          <i class="ri-time-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          {{ dashboard ? money(dashboard.uncollected_ar) : '—' }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span>{{ dashboard ? `${dashboard.open_ar_accounts} open accounts` : '' }}</span>
                  </div>
      </BaseCard>

      <!-- Low Stock Alerts -->
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Low Stock Items</span>
          <i class="ri-alert-line text-lg text-rose-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-rose-600 dark:text-rose-400">
          {{ dashboard ? dashboard.low_stock_skus : '—' }}
        </div>
        <div class="flex items-center justify-between text-xs text-neutral-500 mt-2">
          <span>At or below reorder point</span>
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
            Last 7 days, POS counters and B2B invoices, less refunds and credit notes
          </p>
        </div>
        <div class="flex items-center gap-4 text-xs font-medium">
          <div class="flex items-center gap-2">
            <span class="w-3 h-3 rounded-xs bg-primary" />
            <span class="text-neutral-600 dark:text-neutral-400">{{ withCurrency('Sales incl. tax') }}</span>
          </div>
        </div>
      </div>

      <!-- Interactive SVG Bar Visualization -->
      <BaseSkeleton v-if="!dashboard && !dashboardError" variant="card" :count="1" />
      <p v-else-if="!hasWeeklySales" class="py-6 text-center text-xs text-neutral-500">
        {{ dashboardError || 'No sales in the last 7 days.' }}
      </p>
      <div v-else class="h-48 flex items-end justify-between gap-4 pt-4 border-b border-neutral-200 dark:border-neutral-800">
        <div
          v-for="bar in weekly"
          :key="bar.day"
          class="flex-1 flex flex-col items-center gap-2 group cursor-pointer"
        >
          <!-- Tooltip on hover -->
          <div class="opacity-0 group-hover:opacity-100 transition-opacity text-xs bg-neutral-900 text-white px-2 py-0 rounded-xs font-mono pointer-events-none whitespace-nowrap mb-2">
            {{ money(bar.sales) }} ({{ bar.tx }} txs)
          </div>
          <!-- Bar element -->
          <div class="w-full max-w-12 bg-neutral-100 dark:bg-neutral-800 rounded-t-sm overflow-hidden flex flex-col justify-end h-36">
            <div
              class="w-full bg-primary hover:bg-primary-hover transition-all rounded-t-sm"
              :style="{ height: `${(Math.max(0, bar.sales) / weeklyMax) * 100}%` }"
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

    <BaseSkeleton v-if="loading" variant="card" :count="2" />

    <BaseCard v-else-if="loadError" class="p-6 text-center space-y-4">
      <p class="text-xs text-neutral-600 dark:text-neutral-400">{{ loadError }}</p>
      <BaseButton variant="secondary" size="sm" @click="loadTab">Try again</BaseButton>
    </BaseCard>

    <template v-else>
    <!-- DOMAIN 1: Sales & POS Reports -->
    <div v-if="activeTab === 'sales'" class="space-y-6">
      <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <!-- Daily Basket Metrics -->
        <BaseCard class="p-6 lg:col-span-1 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Basket & Ticket Economics (all time)
          </h4>
          <div v-if="summary" class="space-y-4 divide-y divide-neutral-200 dark:divide-neutral-800">
            <div class="flex items-center justify-between pt-2">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Average Basket Value (ATV)</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(summary.average_transaction_value) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Units Per Basket (UPT)</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ summary.units_per_transaction }} items
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Gross Sales</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(summary.gross_sales) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Discounts Allowed</span>
              <span class="text-sm font-semibold font-mono text-rose-600 dark:text-rose-400">
                -{{ money(summary.discount_amount) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Returns & Credit Notes</span>
              <span class="text-sm font-semibold font-mono text-rose-600 dark:text-rose-400">
                -{{ money(summary.returns_amount) }}
              </span>
            </div>
            <div class="flex items-center justify-between pt-4">
              <span class="text-xs text-neutral-600 dark:text-neutral-400">Sales Tax Collected</span>
              <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                +{{ money(summary.tax_amount) }}
              </span>
            </div>
          </div>
        </BaseCard>

        <!-- Payment Tender Method Reconciliation -->
        <BaseCard class="p-6 lg:col-span-2">
          <div class="flex items-center justify-between mb-4">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Payment Tender Breakdown
            </h4>
            <span class="text-xs text-neutral-400">All completed POS sales</span>
          </div>

          <div class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
                <tr>
                  <th class="py-2 px-4 font-medium">Tender Channel</th>
                  <th class="py-2 px-4 font-medium text-right">Amount Collected</th>
                  <th class="py-2 px-4 font-medium text-right">Share of Total</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                <tr v-if="!tenderRows.length">
                <td colspan="3" class="py-6 px-4 text-center font-sans text-neutral-500">No POS payments yet.</td>
              </tr>
              <tr v-for="t in tenderRows" :key="t.method">
                  <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100 flex items-center gap-2">
                    <i class="ri-wallet-3-line text-primary" />
                    {{ tenderLabel(t.method) }}
                  </td>
                  <td class="py-2 px-4 text-right font-mono font-medium text-neutral-900 dark:text-neutral-100">
                    {{ money(t.amount) }}
                  </td>
                  <td class="py-2 px-4 text-right font-mono text-neutral-500">
                    {{ t.share }}%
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
          POS Sales by Hour of Day (all time, less refunds)
        </h4>
        <p v-if="!hourly.length" class="py-6 text-center text-xs text-neutral-500">No POS sales yet.</p>
        <div v-else class="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-12 gap-2">
          <div
            v-for="slot in hourly"
            :key="slot.hour"
            class="p-2 rounded-sm border border-neutral-200 dark:border-neutral-800 text-center space-y-0"
            :class="getHeatmapIntensityClass(slot.sales)"
          >
            <span class="text-xs font-mono font-medium block">{{ slot.hour }}</span>
            <span class="text-xs font-semibold block">{{ money(slot.sales) }}</span>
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
          <BaseButton variant="secondary" size="sm" @click="exportReport('ar-aging')">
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
              <tr v-if="!arRows.length">
                <td colspan="7" class="py-6 px-4 text-center font-sans text-neutral-500">No outstanding invoices.</td>
              </tr>
              <tr v-for="c in arRows" :key="c.customer_id">
                <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                  {{ c.customer_name }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-500">
                  {{ money(c.credit_limit) }}
                </td>
                <td class="py-2 px-4 text-right text-neutral-900 dark:text-neutral-100">
                  {{ money(c.buckets.current) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_31_to_60) > 0 ? 'text-amber-600 dark:text-amber-400 font-medium' : 'text-neutral-400'">
                  {{ money(c.buckets.days_31_to_60) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_61_to_90) > 0 ? 'text-rose-600 dark:text-rose-400 font-medium' : 'text-neutral-400'">
                  {{ money(c.buckets.days_61_to_90) }}
                </td>
                <td class="py-2 px-4 text-right" :class="Number(c.buckets.days_90_plus) > 0 ? 'text-rose-700 dark:text-rose-300 font-semibold' : 'text-neutral-400'">
                  {{ money(c.buckets.days_90_plus) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ money(c.buckets.total_outstanding) }}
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
        <p v-if="!funnel.length" class="py-6 text-center text-xs text-neutral-500">No quotations or invoices yet.</p>
        <div v-else class="grid grid-cols-1 sm:grid-cols-4 gap-4">
          <div
            v-for="step in funnel"
            :key="step.stage"
            class="p-4 rounded-sm border border-neutral-200 dark:border-neutral-800 space-y-2 bg-neutral-50 dark:bg-neutral-900/40"
          >
            <span class="text-xs font-medium text-neutral-500">{{ step.stage }}</span>
            <div class="text-xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
              {{ money(step.value) }}
            </div>
            <div class="flex items-center justify-between text-xs text-neutral-500">
              <span>{{ step.count }} docs</span>
              <span v-if="step.conversion_pct !== null" class="font-medium text-primary">{{ step.conversion_pct }}% of quotes</span>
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
              Latest bills raised against a purchase order; variances are flagged when the bill is entered
            </p>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">PO / GRN</th>
                <th class="py-2 px-4 font-medium">Vendor Bill</th>
                <th class="py-2 px-4 font-medium text-right">Ordered</th>
                <th class="py-2 px-4 font-medium text-right">Received (before tax)</th>
                <th class="py-2 px-4 font-medium text-right">Billed</th>
                <th class="py-2 px-4 font-medium text-center">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-if="!matchRows.length">
                <td colspan="6" class="py-6 px-4 text-center font-sans text-neutral-500">No vendor bills against purchase orders yet.</td>
              </tr>
              <tr v-for="m in matchRows" :key="m.bill_number">
                <td class="py-2 px-4">
                  <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ m.po_number }}</div>
                  <div class="text-neutral-500">{{ m.grn_number || 'No receipt' }}</div>
                </td>
                <td class="py-2 px-4">
                  <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ m.bill_number }}</div>
                  <div class="font-sans text-neutral-500">{{ m.vendor_name }}</div>
                </td>
                <td class="py-2 px-4 text-right">{{ money(m.ordered_total, m.currency_code) }}</td>
                <td class="py-2 px-4 text-right">{{ money(m.received_value, m.currency_code) }}</td>
                <td class="py-2 px-4 text-right">{{ money(m.billed_total, m.currency_code) }}</td>
                <td class="py-2 px-4 text-center font-sans">
                  <BaseBadge :variant="matchStatus[m.status].variant" size="sm">
                    {{ matchStatus[m.status].label }}
                  </BaseBadge>
                  <p v-if="m.notes" class="text-neutral-500 mt-2">{{ m.notes }}</p>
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
                <th class="py-2 px-4 font-medium text-right">Current (0-30d)</th>
                <th class="py-2 px-4 font-medium text-right">31-60 Days</th>
                <th class="py-2 px-4 font-medium text-right">61-90 Days</th>
                <th class="py-2 px-4 font-medium text-right">90+ Days</th>
                <th class="py-2 px-4 font-medium text-right">Total Payable</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-if="!apRows.length">
                <td colspan="7" class="py-6 px-4 text-center font-sans text-neutral-500">No unpaid vendor bills.</td>
              </tr>
              <tr v-for="v in apRows" :key="v.vendor_id">
                <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                  {{ v.vendor_name }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-500">{{ v.payment_terms }}</td>
                <td class="py-2 px-4 text-right text-neutral-900 dark:text-neutral-100">
                  {{ money(v.buckets.current) }}
                </td>
                <td class="py-2 px-4 text-right text-rose-600 dark:text-rose-400">
                  {{ money(v.buckets.days_31_to_60) }}
                </td>
                <td class="py-2 px-4 text-right text-rose-600 dark:text-rose-400">
                  {{ money(v.buckets.days_61_to_90) }}
                </td>
                <td class="py-2 px-4 text-right text-rose-600 dark:text-rose-400">
                  {{ money(v.buckets.days_90_plus) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ money(v.buckets.total_outstanding) }}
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
              Inventory Valuation
            </h4>
            <p class="text-xs text-neutral-500">
              Stock on hand at each item's current cost price. Total: {{ money(valuationTotal) }}
            </p>
          </div>
          <BaseButton variant="secondary" size="sm" @click="exportReport('inventory-valuation')">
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
                <th class="py-2 px-4 font-medium text-right">Unit Cost</th>
                <th class="py-2 px-4 font-medium text-right">Value</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-if="!valuationRows.length">
                <td colspan="6" class="py-6 px-4 text-center font-sans text-neutral-500">No stock recorded yet.</td>
              </tr>
              <tr v-for="row in valuationRows" :key="`${row.sku}-${row.warehouse_name}`">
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
                  {{ money(row.unit_cost_wac) }}
                </td>
                <td class="py-2 px-4 text-right font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ money(row.total_valuation_wac) }}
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
                  <th class="py-2 px-4 font-medium text-right">POS Sales less returns (all time)</th>
                  <th class="py-2 px-4 font-medium text-right">Cumul. %</th>
                  <th class="py-2 px-4 font-medium text-center">Grade</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
                <tr v-if="!abcRows.length">
                <td colspan="4" class="py-6 px-4 text-center font-sans text-neutral-500">No POS sales to classify yet.</td>
              </tr>
              <tr v-for="item in abcRows" :key="item.sku">
                  <td class="py-2 px-4 font-sans font-medium text-neutral-900 dark:text-neutral-100">
                    {{ item.product_name }}
                  </td>
                  <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                    {{ money(item.annual_consumption_value) }}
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
                <tr v-if="!batchRows.length">
                <td colspan="4" class="py-6 px-4 text-center font-sans text-neutral-500">No batches with an expiry date in stock.</td>
              </tr>
              <tr v-for="b in batchRows" :key="`${b.sku}-${b.batch_number}`">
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
                      :variant="batchStatus[b.status].variant"
                      size="sm"
                    >
                      {{ batchStatus[b.status].label }}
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

        <div v-if="tax" class="grid grid-cols-1 md:grid-cols-3 gap-6">
          <!-- Output Tax Column -->
          <div class="p-4 rounded-sm border border-neutral-200 dark:border-neutral-800 space-y-4 bg-neutral-50 dark:bg-neutral-900/40">
            <div class="flex items-center justify-between text-neutral-700 dark:text-neutral-300 font-medium text-xs">
              <span>Output Tax (Sales & Invoices)</span>
              <i class="ri-arrow-up-circle-line text-primary text-base" />
            </div>
            <div class="space-y-2 text-xs font-mono">
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">POS Tax Collected:</span>
                <span>{{ money(tax.output_tax_sales) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">B2B Tax Invoiced:</span>
                <span>{{ money(tax.output_tax_invoices) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">Returns &amp; Credit Notes:</span>
                <span>{{ money(0 - Number(tax.output_tax_reversals)) }}</span>
              </div>
              <div class="border-t border-neutral-200 dark:border-neutral-700 pt-2 flex justify-between font-semibold text-sm text-neutral-900 dark:text-neutral-100">
                <span class="font-sans">Total Output Tax:</span>
                <span>{{ money(tax.total_output_tax) }}</span>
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
                <span class="text-neutral-500 font-sans">Tax on Purchase Orders:</span>
                <span>{{ money(tax.input_tax_purchases) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-neutral-500 font-sans">Debit Notes:</span>
                <span>{{ money(0 - Number(tax.input_tax_reversals)) }}</span>
              </div>
              <div class="border-t border-neutral-200 dark:border-neutral-700 pt-2 flex justify-between font-semibold text-sm text-neutral-900 dark:text-neutral-100">
                <span class="font-sans">Total Input Tax Credit:</span>
                <span>{{ money(tax.total_input_tax_credit) }}</span>
              </div>
            </div>
          </div>

          <!-- Net Settlement Column -->
          <div class="p-4 rounded-sm border border-primary/30 space-y-4 bg-primary-surface/30 dark:bg-primary/10">
            <div class="flex items-center justify-between text-primary font-medium text-xs">
              <span>Output Tax less Input Tax</span>
              <i class="ri-government-line text-primary text-base" />
            </div>
            <div class="space-y-2 text-xs font-mono">
              <div class="text-xs text-neutral-600 dark:text-neutral-400 font-sans">
                All time. Only tax recorded on a note is deducted; a note entered as a single amount has none.
              </div>
              <div class="text-2xl font-semibold text-neutral-900 dark:text-neutral-100 pt-2">
                {{ money(tax.net_tax_payable) }}
              </div>
              <span class="text-xs text-neutral-500 font-sans block">
                Output Tax ({{ money(tax.total_output_tax) }}) minus Input Tax ({{ money(tax.total_input_tax_credit) }})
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
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Profit & Loss Statement
          </h4>
          <BaseLookupSelect
            v-model="pnlYear"
            resource="fiscal-years"
            label="Fiscal Year"
            :static-options="[{ value: '', label: 'All time' }]"
          />

          <BaseSkeleton v-if="pnlLoading" class="h-32 w-full" />
          <p v-else-if="pnlError" class="py-6 text-center text-xs text-status-danger" role="alert">{{ pnlError }}</p>
          <p v-else-if="!pnl || !hasPnl" class="py-6 text-center text-xs text-neutral-500">
            {{ pnlYear ? 'No revenue or expenses were posted in this fiscal year.' : 'No revenue or expenses have been posted to the ledger yet.' }}
          </p>
          <div v-else class="space-y-2 text-xs divide-y divide-neutral-200 dark:divide-neutral-800">
            <div class="flex justify-between pt-2 font-medium text-neutral-900 dark:text-neutral-100">
              <span>Revenue</span>
              <span class="font-mono">{{ money(pnl.net_sales_revenue) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Less: Cost of Goods Sold (COGS)</span>
              <span class="font-mono">-{{ money(pnl.total_cogs) }}</span>
            </div>
            <div class="flex justify-between pt-2 font-semibold text-emerald-600 dark:text-emerald-400">
              <span>Gross Profit</span>
              <span class="font-mono">{{ money(pnl.gross_profit) }}</span>
            </div>
            <div class="flex justify-between pt-2 text-rose-600">
              <span>Less: Operating Expenses (OPEX)</span>
              <span class="font-mono">-{{ money(pnl.total_opex) }}</span>
            </div>
            <div class="flex justify-between pt-2 font-semibold text-sm text-neutral-900 dark:text-neutral-100 border-t-2 border-neutral-300 dark:border-neutral-700">
              <span>Net Profit</span>
              <span class="font-mono">{{ money(pnl.net_profit) }}</span>
            </div>
          </div>
        </BaseCard>

        <!-- Balance Sheet -->
        <BaseCard class="p-6 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Balance Sheet Position
          </h4>
          <BaseInput v-model="balanceDate" type="date" label="As of" hint="Leave empty to include every posted entry." />

          <BaseSkeleton v-if="balanceLoading" class="h-32 w-full" />
          <p v-else-if="balanceError" class="py-6 text-center text-xs text-status-danger" role="alert">{{ balanceError }}</p>
          <p v-else-if="!balance || !hasBalance" class="py-6 text-center text-xs text-neutral-500">
            {{ balanceDate ? 'No balances had been posted by this date.' : 'No balances have been posted to the ledger yet.' }}
          </p>
          <div v-else class="space-y-4 text-xs divide-y divide-neutral-200 dark:divide-neutral-800">
            <div class="pt-2 space-y-2">
              <div class="flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
                <span>Total Assets</span>
                <span class="font-mono">{{ money(balance.total_assets) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Current Assets (Cash, AR, Stock)</span>
                <span class="font-mono">{{ money(balance.total_current_assets) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Net Fixed Assets</span>
                <span class="font-mono">{{ money(balance.total_non_current_assets) }}</span>
              </div>
            </div>

            <div class="pt-2 space-y-2">
              <div class="flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
                <span>Total Liabilities</span>
                <span class="font-mono">{{ money(balance.total_liabilities) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500 pl-2">
                <span>Current Liabilities (AP, Taxes)</span>
                <span class="font-mono">{{ money(balance.total_current_liabilities) }}</span>
              </div>
            </div>

            <div class="pt-2 flex justify-between font-semibold text-neutral-900 dark:text-neutral-100">
              <span>Equity (assets less liabilities)</span>
              <span class="font-mono">{{ money(balance.total_equity) }}</span>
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

        <p class="py-6 text-center text-xs text-neutral-500">
          Nothing to show. The POS does not record manager overrides yet.
        </p>
      </BaseCard>
    </div>

    </template>

    <!-- ESC/POS Thermal Z-Report ASCII Modal Preview -->
    <BaseModal
      v-model="showThermalModal"
      title="Cashier Shift Z-Report (80mm Thermal Print Preview)"
      size="md"
    >
      <BaseSkeleton v-if="shiftLoading" variant="card" :count="1" />
      <p v-else-if="shiftError" class="py-6 text-center text-xs text-neutral-500">{{ shiftError }}</p>
      <p v-else-if="!shift" class="py-6 text-center text-xs text-neutral-500">
        No cashier shift has been opened yet.
      </p>
      <pre
        v-else
        data-print-area="receipt"
        class="bg-white text-neutral-900 border border-neutral-200 p-4 rounded-sm font-mono text-xs overflow-x-auto leading-tight"
      >{{ slipText }}</pre>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="secondary" size="sm" @click="showThermalModal = false">
            Close
          </BaseButton>
          <BaseButton variant="primary" size="sm" :disabled="!shift" @click="printSlip">
            <i class="ri-printer-line mr-2" />
            Print to Thermal
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, computed, watch, onMounted } from 'vue'

// Amounts arrive from the API as decimal strings.
type Amount = string | number

interface SalesSummary {
  gross_sales: Amount
  discount_amount: Amount
  returns_amount: Amount
  net_sales: Amount
  tax_amount: Amount
  cogs_amount: Amount
  gross_profit: Amount
  gross_margin_pct: Amount
  transaction_count: number
  average_transaction_value: Amount
  units_per_transaction: Amount
}
interface Dashboard {
  summary: SalesSummary
  sparkline_sales: { date: string; sales: number; tx: number }[]
  uncollected_ar: Amount
  open_ar_accounts: number
  low_stock_skus: number
}
interface Shift {
  shift_id: string
  status: string
  cashier_name: string
  register_name: string
  opened_at: string
  closed_at: string | null
  opening_float: Amount
  cash_sales: Amount
  cash_out: Amount
  cash_refunds: Amount
  expected_cash: Amount
  actual_cash_counted: Amount | null
  variance: Amount | null
  tender_totals: Record<string, Amount>
  total_gross_sales: Amount
  total_tax_collected: Amount
  total_discount_given: Amount
  void_count: number
  total_void_amount: Amount
}
interface HourSlot { hour: string; sales: number; count: number }
interface Buckets {
  current: Amount
  days_31_to_60: Amount
  days_61_to_90: Amount
  days_90_plus: Amount
  total_outstanding: Amount
}
interface CustomerAging { customer_id: string; customer_name: string; credit_limit: Amount; buckets: Buckets }
interface VendorAging { vendor_id: string; vendor_name: string; payment_terms: string; buckets: Buckets }
interface FunnelStep { stage: string; count: number; value: number; conversion_pct: number | null }
interface BillMatch {
  po_number: string
  grn_number: string
  bill_number: string
  vendor_name: string
  currency_code: string
  ordered_total: Amount
  received_value: Amount
  billed_total: Amount
  status: 'FLAGGED' | 'NOT_RECEIVED' | 'NOT_FLAGGED'
  notes: string
}
interface ValuationRow {
  sku: string
  barcode: string
  product_name: string
  warehouse_name: string
  on_hand_qty: Amount
  unit_cost_wac: Amount
  total_valuation_wac: Amount
}
interface AbcRow {
  sku: string
  product_name: string
  annual_consumption_value: Amount
  cumulative_value_pct: Amount
  abc_grade: 'A' | 'B' | 'C'
}
interface BatchRow {
  sku: string
  batch_number: string
  product_name: string
  days_to_expiry: number
  status: 'OK' | 'EXPIRING_SOON' | 'EXPIRED'
}
interface TaxLiability {
  output_tax_sales: Amount
  output_tax_invoices: Amount
  output_tax_reversals: Amount
  total_output_tax: Amount
  input_tax_purchases: Amount
  input_tax_reversals: Amount
  total_input_tax_credit: Amount
  net_tax_payable: Amount
}
interface ProfitAndLoss {
  net_sales_revenue: Amount
  total_cogs: Amount
  gross_profit: Amount
  total_opex: Amount
  net_profit: Amount
}
interface BalanceSheet {
  total_assets: Amount
  total_current_assets: Amount
  total_non_current_assets: Amount
  total_liabilities: Amount
  total_current_liabilities: Amount
  total_equity: Amount
}

const branding = useBrandingStore()
const money = branding.formatMoney
const withCurrency = branding.withCurrency
const api = useApi()
const exportReport = useReportExport()

const matchStatus = {
  FLAGGED: { label: 'Flagged', variant: 'danger' },
  NOT_RECEIVED: { label: 'Not received', variant: 'warning' },
  NOT_FLAGGED: { label: 'No variance flagged', variant: 'success' },
} as const
const batchStatus = {
  OK: { label: 'OK', variant: 'success' },
  EXPIRING_SOON: { label: 'Expiring soon', variant: 'warning' },
  EXPIRED: { label: 'Expired', variant: 'danger' },
} as const

const reportTabs = [
  { id: 'sales', label: '1. Sales & POS', icon: 'ri-shopping-cart-2-line' },
  { id: 'ar', label: '2. Accounts Receivable (AR)', icon: 'ri-file-user-line' },
  { id: 'ap', label: '3. Accounts Payable (AP)', icon: 'ri-truck-line' },
  { id: 'inventory', label: '4. Inventory & Valuation', icon: 'ri-box-3-line' },
  { id: 'tax', label: '5. Tax & Compliance', icon: 'ri-government-line' },
  { id: 'financial', label: '6. Double-Entry Financials', icon: 'ri-booklet-line' },
  { id: 'audit', label: '7. Audit & Security', icon: 'ri-shield-check-line' },
]
const activeTab = ref('sales')
const loading = ref(true)
const loadError = ref('')

// Everything starts empty; only what the server returns is ever shown.
const dashboard = ref<Dashboard | null>(null)
const dashboardError = ref('')
const tenders = ref<Record<string, Amount>>({})
const hourly = ref<HourSlot[]>([])
const arRows = ref<CustomerAging[]>([])
const funnel = ref<FunnelStep[]>([])
const matchRows = ref<BillMatch[]>([])
const apRows = ref<VendorAging[]>([])
const valuationRows = ref<ValuationRow[]>([])
const abcRows = ref<AbcRow[]>([])
const batchRows = ref<BatchRow[]>([])
const tax = ref<TaxLiability | null>(null)
const pnl = ref<ProfitAndLoss | null>(null)
const pnlYear = ref('') // fiscal year id; empty means all time
const pnlLoading = ref(false)
const pnlError = ref('')
const balance = ref<BalanceSheet | null>(null)
const balanceDate = ref('') // YYYY-MM-DD; empty means every posted entry
const balanceLoading = ref(false)
const balanceError = ref('')

const summary = computed(() => dashboard.value?.summary ?? null)
// Without a posted cost the margin would read 100%, which says nothing.
const hasCost = computed(() => Number(summary.value?.cogs_amount ?? 0) !== 0)
const marginLabel = computed(() =>
  summary.value && hasCost.value && Number(summary.value.net_sales) !== 0 ? `${summary.value.gross_margin_pct}%` : '—',
)
const weekly = computed(() => (dashboard.value?.sparkline_sales ?? []).map((d) => ({ day: d.date, sales: d.sales, tx: d.tx })))
const weeklyMax = computed(() => Math.max(1, ...weekly.value.map((d) => d.sales)))
const hasWeeklySales = computed(() => weekly.value.some((d) => d.tx > 0 || d.sales !== 0))
const tenderRows = computed(() => {
  const entries = Object.entries(tenders.value)
  const total = entries.reduce((sum, [, amount]) => sum + Number(amount), 0)
  return entries.map(([method, amount]) => ({
    method,
    amount,
    share: total === 0 ? '0.0' : ((Number(amount) / total) * 100).toFixed(1),
  }))
})
const valuationTotal = computed(
  () => valuationRows.value.reduce((cents, r) => cents + Math.round(Number(r.total_valuation_wac) * 100), 0) / 100,
)
const hasPnl = computed(
  () => !!pnl.value && [pnl.value.net_sales_revenue, pnl.value.total_cogs, pnl.value.total_opex].some((v) => Number(v) !== 0),
)
const hasBalance = computed(
  () => !!balance.value && [balance.value.total_assets, balance.value.total_liabilities].some((v) => Number(v) !== 0),
)

const tenderNames: Record<string, string> = { cash: 'Cash', card: 'Card', qr_upi: 'QR / UPI', qr_code: 'QR / UPI', store_credit: 'Store Credit', customer_credit: 'Customer Credit' }
const tenderLabel = (method: string) => tenderNames[method] ?? method

const getHeatmapIntensityClass = (sales: number) => {
  const ratio = sales / Math.max(1, ...hourly.value.map((h) => h.sales))
  if (ratio >= 0.75) return 'bg-primary text-white font-semibold'
  if (ratio >= 0.5) return 'bg-primary/70 text-white font-medium'
  if (ratio >= 0.25) return 'bg-primary-surface text-primary font-medium dark:bg-primary/30 dark:text-neutral-100'
  return 'bg-neutral-50 text-neutral-600 dark:bg-neutral-900 dark:text-neutral-400'
}

async function fetchReport<T>(path: string): Promise<T | undefined> {
  const res = await api.get<T>(`/reports/${path}`)
  if (!res.success) throw new Error(res.error?.message || 'The report could not be loaded')
  return res.data
}

const errorMessage = (err: unknown) => (err instanceof Error ? err.message : 'The report could not be loaded')

async function loadDashboard() {
  dashboardError.value = ''
  try {
    dashboard.value = (await fetchReport<Dashboard>('dashboard')) ?? null
  } catch (err) {
    dashboardError.value = errorMessage(err)
  }
}

let pnlSequence = 0
async function loadPnl() {
  const sequence = ++pnlSequence
  pnlLoading.value = true
  pnlError.value = ''
  try {
    const query = pnlYear.value ? `?fiscal_year_id=${encodeURIComponent(pnlYear.value)}` : ''
    const report = await fetchReport<ProfitAndLoss>(`financial/pnl${query}`)
    if (sequence === pnlSequence) pnl.value = report ?? null
  } catch (err) {
    if (sequence === pnlSequence) pnlError.value = errorMessage(err)
  } finally {
    if (sequence === pnlSequence) pnlLoading.value = false
  }
}

let balanceSequence = 0
async function loadBalance() {
  const sequence = ++balanceSequence
  balanceLoading.value = true
  balanceError.value = ''
  try {
    const query = balanceDate.value ? `?as_of=${encodeURIComponent(balanceDate.value)}` : ''
    const report = await fetchReport<BalanceSheet>(`financial/balance-sheet${query}`)
    if (sequence === balanceSequence) balance.value = report ?? null
  } catch (err) {
    if (sequence === balanceSequence) balanceError.value = errorMessage(err)
  } finally {
    if (sequence === balanceSequence) balanceLoading.value = false
  }
}

const loaders: Record<string, () => Promise<void>> = {
  sales: async () => {
    const [t, h] = await Promise.all([
      fetchReport<Record<string, Amount>>('sales/tender'),
      fetchReport<HourSlot[]>('sales/hourly-heatmap'),
      loadDashboard(),
    ])
    if (dashboardError.value) throw new Error(dashboardError.value)
    tenders.value = t ?? {}
    hourly.value = h ?? []
  },
  ar: async () => {
    const [aging, steps] = await Promise.all([fetchReport<CustomerAging[]>('ar/aging'), fetchReport<FunnelStep[]>('ar/funnel')])
    arRows.value = aging ?? []
    funnel.value = steps ?? []
  },
  ap: async () => {
    const [match, aging] = await Promise.all([fetchReport<BillMatch[]>('ap/3-way-match'), fetchReport<VendorAging[]>('ap/aging')])
    matchRows.value = match ?? []
    apRows.value = aging ?? []
  },
  inventory: async () => {
    const [valuation, abc, batches] = await Promise.all([
      fetchReport<ValuationRow[]>('inventory/valuation'),
      fetchReport<AbcRow[]>('inventory/abc'),
      fetchReport<BatchRow[]>('inventory/batch-expiry'),
    ])
    valuationRows.value = valuation ?? []
    abcRows.value = abc ?? []
    batchRows.value = batches ?? []
  },
  tax: async () => {
    tax.value = (await fetchReport<TaxLiability>('tax/net-liability')) ?? null
  },
  financial: async () => {
    await Promise.all([loadBalance(), loadPnl()])
  },
  audit: async () => {},
}

let loadSequence = 0
async function loadTab() {
  const sequence = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    await loaders[activeTab.value]?.()
  } catch (err) {
    if (sequence === loadSequence) loadError.value = errorMessage(err)
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

// Z-report slip for the most recently opened shift
const showThermalModal = ref(false)
const shift = ref<Shift | null>(null)
const shiftLoading = ref(false)
const shiftError = ref('')

async function openThermalSlipModal() {
  showThermalModal.value = true
  shiftLoading.value = true
  shiftError.value = ''
  try {
    shift.value = (await fetchReport<Shift>('sales/cashier-z')) ?? null
  } catch (err) {
    shift.value = null
    shiftError.value = errorMessage(err)
  } finally {
    shiftLoading.value = false
  }
}

const slipText = computed(() => {
  const z = shift.value
  if (!z) return ''
  const width = 42
  const rule = '='.repeat(width)
  const dash = '-'.repeat(width)
  const center = (text: string) => ' '.repeat(Math.max(0, Math.floor((width - text.length) / 2))) + text
  const row = (label: string, value: string) => label + ' '.repeat(Math.max(1, width - label.length - value.length)) + value
  const amount = (label: string, value: Amount) => row(label, money(value))
  const lines = [
    rule,
    center((branding.data?.organization_name ?? '').toUpperCase()),
    center('CASHIER SHIFT Z-REPORT'),
    center(z.closed_at ? 'FINAL SETTLEMENT' : 'SHIFT STILL OPEN'),
    rule,
    row('Shift ID:', z.shift_id.slice(0, 8)),
    row('Register:', z.register_name),
    row('Cashier:', z.cashier_name),
    row('Opened:', branding.formatDateTime(z.opened_at)),
    ...(z.closed_at ? [row('Closed:', branding.formatDateTime(z.closed_at))] : []),
    dash,
    amount('Opening Float:', z.opening_float),
    amount('Cash Sales:', z.cash_sales),
    amount('Safe Drops:', -Number(z.cash_out)),
    amount('Cash Refunds:', -Number(z.cash_refunds)),
    dash,
    amount('EXPECTED CASH:', z.expected_cash),
    ...(z.actual_cash_counted === null ? [] : [amount('ACTUAL COUNTED:', z.actual_cash_counted)]),
    ...(z.variance === null ? [] : [amount('VARIANCE (OVER/SHORT):', z.variance)]),
  ]
  const nonCash = Object.entries(z.tender_totals).filter(([method]) => method !== 'cash')
  if (nonCash.length) {
    lines.push(dash, center('NON-CASH TENDER BREAKDOWN'))
    for (const [method, value] of nonCash) lines.push(amount(`${tenderLabel(method)}:`, value))
  }
  lines.push(
    dash,
    amount('Gross Sales:', z.total_gross_sales),
    amount('Discounts Given:', z.total_discount_given),
    amount('Tax Collected:', z.total_tax_collected),
    amount(`Voids (${z.void_count} orders):`, z.total_void_amount),
    rule,
    center('*** END OF Z-REPORT ***'),
    rule,
  )
  return lines.join('\n')
})

const printSlip = () => window.print()

watch(activeTab, loadTab)
watch(pnlYear, loadPnl)
watch(balanceDate, loadBalance)

onMounted(() => {
  branding.load()
  loadTab()
})
</script>
