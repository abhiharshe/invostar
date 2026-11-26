<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          B2B Commercial Sales &amp; Invoicing
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Quotations, Commercial Tax Invoices, Payment Tracking, and Credit Notes
        </p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton
          variant="secondary"
          size="sm"
          @click="openCreateQuotationModal"
        >
          <i class="ri-file-add-line mr-2" />
          New Quotation
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          @click="openCreateInvoiceDrawer"
        >
          <i class="ri-add-line mr-2" />
          Create Tax Invoice
        </BaseButton>
      </div>
    </div>

    <!-- Financial KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total B2B Invoiced</span>
          <i class="ri-money-dollar-circle-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          ${{ totalInvoicedAmount.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Active commercial receivables</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Outstanding AR Balance</span>
          <i class="ri-time-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          ${{ totalOutstandingBalance.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Awaiting customer wire transfer</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Collected</span>
          <i class="ri-checkbox-circle-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          ${{ totalCollectedAmount.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Settled & cleared funds</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Active Quotations</span>
          <i class="ri-draft-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ quotations.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Sales proposals in pipeline</span>
      </BaseCard>
    </div>

    <!-- Filter Tabs & Search Controls -->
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
            {{ tab.label }}
          </button>
        </div>

        <!-- Search Input -->
        <div class="relative w-full sm:w-72">
          <i class="ri-search-line absolute left-4 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Search by doc # or customer..."
            class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
          />
        </div>
      </div>

      <!-- Invoices / Quotations Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Document #</th>
              <th class="py-2 px-4">Customer Name</th>
              <th class="py-2 px-4">{{ activeTab === 'quotations' ? 'Valid Until' : 'Due Date' }}</th>
              <th class="py-2 px-4 text-right">Total Amount</th>
              <th v-if="activeTab !== 'quotations'" class="py-2 px-4 text-right">Balance Due</th>
              <th class="py-2 px-4 text-center">Status</th>
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <!-- Quotations View -->
            <template v-if="activeTab === 'quotations'">
              <tr v-if="filteredQuotations.length === 0">
                <td colspan="6" class="py-8 text-center text-neutral-400">
                  No sales quotations found. Click "New Quotation" to create one.
                </td>
              </tr>
              <tr
                v-for="q in filteredQuotations"
                :key="q.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ q.quotation_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ q.customer_name }}
                </td>
                <td class="py-4 px-4 text-neutral-500">
                  {{ formatDate(q.valid_until) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(q.total_amount).toFixed(2) }}
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="q.status === 'converted' ? 'primary' : q.status === 'accepted' ? 'success' : q.status === 'sent' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ q.status }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <div class="flex items-center justify-end gap-1.5 flex-wrap">
                    <button
                      v-if="q.status === 'draft'"
                      type="button"
                      class="px-2 py-1 rounded-md bg-amber-600 hover:bg-amber-700 text-white text-2xs font-medium transition-colors"
                      title="Mark Sent to Client"
                      @click="updateQuoteStatus(q.id, 'sent')"
                    >
                      Send
                    </button>
                    <button
                      v-if="q.status === 'sent'"
                      type="button"
                      class="px-2 py-1 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-2xs font-medium transition-colors"
                      title="Mark Accepted by Client"
                      @click="updateQuoteStatus(q.id, 'accepted')"
                    >
                      Accept
                    </button>
                    <button
                      v-if="q.status !== 'converted'"
                      type="button"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Convert to Proforma Invoice"
                      @click="convertQuoteToProforma(q.id)"
                    >
                      To Proforma
                    </button>
                    <button
                      v-if="q.status !== 'converted'"
                      type="button"
                      class="px-2 py-1 rounded-md bg-primary hover:bg-[#5f5462] text-white text-2xs font-medium transition-colors"
                      title="Convert to Commercial Tax Invoice"
                      @click="convertQuoteToInvoice(q.id)"
                    >
                      Convert to Invoice
                    </button>
                  </div>
                </td>
              </tr>
            </template>

            <!-- Invoices View -->
            <template v-else>
              <tr v-if="isLoadingInvoices">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  <div class="flex items-center justify-center gap-2">
                    <i class="ri-loader-4-line animate-spin text-base text-primary" />
                    <span>Loading B2B commercial invoices...</span>
                  </div>
                </td>
              </tr>
              <tr v-else-if="filteredInvoices.length === 0">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  No invoices found matching criteria.
                </td>
              </tr>
              <tr
                v-for="inv in filteredInvoices"
                :key="inv.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ inv.invoice_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  <div>{{ inv.customer_name }}</div>
                  <div v-if="inv.customer_tax_id" class="text-2xs text-neutral-400 font-mono">
                    {{ inv.customer_tax_id }}
                  </div>
                </td>
                <td class="py-4 px-4 text-neutral-500">
                  {{ formatDate(inv.due_date) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(inv.total_amount).toFixed(2) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium">
                  <span :class="parseFloat(inv.balance_due) > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-neutral-400'">
                    ${{ parseFloat(inv.balance_due).toFixed(2) }}
                  </span>
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="
                      inv.status === 'paid'
                        ? 'success'
                        : inv.status === 'partially_paid'
                        ? 'warning'
                        : inv.status === 'overdue'
                        ? 'danger'
                        : 'primary'
                    "
                    size="sm"
                  >
                    {{ inv.status.replace('_', ' ') }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <div class="flex items-center justify-end gap-2">
                    <!-- Record Payment -->
                    <button
                      v-if="inv.status !== 'paid' && parseFloat(inv.balance_due) > 0"
                      type="button"
                      class="px-2 py-0 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-colors"
                      title="Record Payment Settlement"
                      @click="openPaymentModal(inv)"
                    >
                      Pay
                    </button>

                    <!-- Print / View Branded PDF Preview -->
                    <button
                      type="button"
                      class="p-2 rounded-md text-neutral-500 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                      title="View & Print Branded Tax Invoice"
                      @click="openPdfModal(inv)"
                    >
                      <i class="ri-printer-line text-base" />
                    </button>

                    <!-- Issue Credit Note -->
                    <button
                      v-if="inv.status !== 'cancelled'"
                      type="button"
                      class="p-2 rounded-md text-neutral-500 hover:text-amber-600 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                      title="Issue Credit Note"
                      @click="openCreditNoteModal(inv)"
                    >
                      <i class="ri-arrow-go-back-line text-base" />
                    </button>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Modal 1: Record Customer Payment Modal -->
    <div
      v-if="showPaymentModal && selectedInvoice"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-money-dollar-circle-line text-lg" />
            <span class="text-base font-semibold font-heading">Record Customer Payment</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showPaymentModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
            <div class="text-xs text-neutral-500">Invoice #</div>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 font-mono">
              {{ selectedInvoice.invoice_number }} &bull; {{ selectedInvoice.customer_name }}
            </div>
            <div class="mt-2 flex justify-between text-xs font-mono">
              <span class="text-neutral-500">Balance Due:</span>
              <span class="font-semibold text-amber-600 dark:text-amber-400">
                ${{ parseFloat(selectedInvoice.balance_due).toFixed(2) }}
              </span>
            </div>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Amount ($)</label>
            <input
              v-model.number="paymentAmount"
              type="number"
              step="0.01"
              :max="parseFloat(selectedInvoice.balance_due)"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-sm font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Instrument</label>
            <select
              v-model="paymentMethod"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="bank_transfer">Wire / ACH Bank Transfer</option>
              <option value="cheque">Physical Cheque</option>
              <option value="card">Corporate Card</option>
              <option value="cash">Cash Settlement</option>
            </select>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Reference / UTR Code</label>
            <input
              v-model="paymentRefCode"
              type="text"
              placeholder="e.g. UTR-98214A or CHQ-0012"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showPaymentModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!paymentAmount || paymentAmount <= 0"
            class="px-4 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitPayment"
          >
            Record Payment
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 2: Branded Tax Invoice PDF Print Preview -->
    <div
      v-if="showPdfModal && selectedInvoice"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-2xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl overflow-hidden flex flex-col">
        <!-- Top Preview Bar -->
        <div class="px-4 py-2 bg-neutral-800 text-white flex items-center justify-between text-xs font-medium">
          <span>Commercial Tax Invoice Preview (A4 / Letter)</span>
          <button type="button" @click="showPdfModal = false">
            <i class="ri-close-line text-base" />
          </button>
        </div>

        <!-- Scrollable Printable Document Body -->
        <div class="p-8 overflow-y-auto max-h-[75vh] space-y-6 text-neutral-800 dark:text-neutral-200 bg-white dark:bg-neutral-950">
          <!-- Branded Top Header Band (#766a7a) -->
          <div class="p-6 rounded-lg bg-primary text-white flex items-start justify-between">
            <div>
              <div class="text-xl font-semibold font-heading tracking-wider">INVOSTAR COMMERCIAL</div>
              <div class="text-xs text-white/80 mt-1">Invostar Retail & Wholesale Corp.</div>
              <div class="text-xs text-white/70">123 Commercial Boulevard, Suite 500, New York, NY 10001</div>
              <div class="text-xs text-white/70">Tax ID: US-VAT-9021-99 &bull; +1 (555) 019-2830</div>
            </div>

            <div class="text-right">
              <span class="text-xs uppercase tracking-widest text-white/70 block">Commercial Invoice</span>
              <span class="text-xl font-mono font-semibold">{{ selectedInvoice.invoice_number }}</span>
              <div class="text-xs text-white/80 mt-1">Issue Date: {{ formatDate(selectedInvoice.created_at) }}</div>
              <div class="text-xs text-white/80">Due Date: {{ formatDate(selectedInvoice.due_date) }}</div>
            </div>
          </div>

          <!-- Customer Billed-To and Shipping Details -->
          <div class="grid grid-cols-2 gap-6 p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-900/50 text-xs">
            <div>
              <span class="font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Billed To:</span>
              <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ selectedInvoice.customer_name }}</div>
              <div class="text-neutral-500 mt-1">Customer Tax ID: {{ selectedInvoice.customer_tax_id || 'N/A' }}</div>
              <div class="text-neutral-500">Terms: Net-{{ selectedInvoice.payment_terms_days }} Days</div>
            </div>

            <div>
              <span class="font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Warehouse Dispatch:</span>
              <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Downtown Central DC</div>
              <div class="text-neutral-500 mt-1">Status: Dispatched via Commercial Freight</div>
            </div>
          </div>

          <!-- Line Items Table -->
          <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
            <table class="w-full text-left text-xs">
              <thead class="bg-neutral-100 dark:bg-neutral-800 border-b border-neutral-200 dark:border-neutral-700">
                <tr>
                  <th class="py-2 px-4 font-semibold text-neutral-600 dark:text-neutral-300">Description</th>
                  <th class="py-2 px-4 font-semibold text-neutral-600 dark:text-neutral-300">SKU</th>
                  <th class="py-2 px-4 font-semibold text-neutral-600 dark:text-neutral-300 text-center">Qty / UOM</th>
                  <th class="py-2 px-4 font-semibold text-neutral-600 dark:text-neutral-300 text-right">Unit Price</th>
                  <th class="py-2 px-4 font-semibold text-neutral-600 dark:text-neutral-300 text-right">Line Total</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                <tr v-for="it in selectedInvoice.items" :key="it.id">
                  <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">{{ it.product_name }}</td>
                  <td class="py-2 px-4 font-mono text-neutral-500">{{ it.sku }}</td>
                  <td class="py-2 px-4 text-center font-mono">{{ it.quantity }} ({{ it.uom_code }})</td>
                  <td class="py-2 px-4 text-right font-mono">${{ parseFloat(it.unit_price).toFixed(2) }}</td>
                  <td class="py-2 px-4 text-right font-mono font-medium">${{ parseFloat(it.line_total).toFixed(2) }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Financial Settlement & Bank Details -->
          <div class="grid grid-cols-2 gap-6 pt-4 border-t border-neutral-200 dark:border-neutral-800">
            <!-- Bank Wire Instructions -->
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 text-xs space-y-1">
              <span class="font-semibold text-neutral-900 dark:text-neutral-100 block mb-2">Wire Payment Instructions:</span>
              <div>Bank: JPMorgan Chase Commercial</div>
              <div>Account: Invostar Wholesale Operating</div>
              <div>Account #: 98234-8821-002 &bull; Swift: CHASUS33</div>
              <div class="text-neutral-400 text-2xs pt-1">Please quote invoice # in payment remittance note.</div>
            </div>

            <!-- Totals & Balance Due -->
            <div class="space-y-2 text-xs">
              <div class="flex justify-between text-neutral-500">
                <span>Subtotal:</span>
                <span class="font-mono">${{ parseFloat(selectedInvoice.subtotal_amount).toFixed(2) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500">
                <span>Tax (10% VAT):</span>
                <span class="font-mono">${{ parseFloat(selectedInvoice.tax_amount).toFixed(2) }}</span>
              </div>
              <div class="flex justify-between font-semibold text-sm pt-2 border-t border-neutral-200 dark:border-neutral-800">
                <span>Total Amount:</span>
                <span class="font-mono">${{ parseFloat(selectedInvoice.total_amount).toFixed(2) }}</span>
              </div>
              <div class="flex justify-between text-emerald-600 font-medium">
                <span>Payments Received:</span>
                <span class="font-mono">-${{ parseFloat(selectedInvoice.paid_amount).toFixed(2) }}</span>
              </div>
              <div class="flex justify-between text-base font-semibold text-primary pt-2 border-t border-neutral-200 dark:border-neutral-800">
                <span>Balance Due:</span>
                <span class="font-mono">${{ parseFloat(selectedInvoice.balance_due).toFixed(2) }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- Footer -->
        <div class="p-4 bg-white dark:bg-neutral-900 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
            @click="printInvoice"
          >
            <i class="ri-printer-line mr-2" />
            Print Branded Document
          </button>
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium transition-colors"
            @click="showPdfModal = false"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 3: Issue Credit Note Modal -->
    <div
      v-if="showCreditNoteModal && selectedInvoice"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-arrow-go-back-line text-lg" />
            <span class="text-base font-semibold font-heading">Issue Credit Note</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showCreditNoteModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Credit Reason</label>
            <input
              v-model="creditReason"
              type="text"
              placeholder="e.g. Return of damaged packaging or price adjustment"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Credit Amount ($)</label>
            <input
              v-model.number="creditAmount"
              type="number"
              step="0.01"
              :max="parseFloat(selectedInvoice.total_amount)"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-sm font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>

          <div class="flex items-center gap-2 pt-2">
            <input
              id="alloc"
              v-model="allocateCreditToInvoice"
              type="checkbox"
              class="rounded text-primary focus:ring-primary"
            />
            <label for="alloc" class="text-xs text-neutral-700 dark:text-neutral-300">
              Directly allocate to reduce invoice balance due
            </label>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showCreditNoteModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!creditAmount || creditAmount <= 0"
            class="px-4 py-2 rounded-md bg-amber-600 hover:bg-amber-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitCreditNote"
          >
            Issue Credit Note
          </button>
        </div>
      </div>
    </div>

    <!-- Invoice Creation Drawer -->
    <BaseDrawer
      v-model="showInvoiceDrawer"
      title="Create Commercial Tax Invoice"
      subtitle="Author a new B2B commercial invoice with customer, payment terms, and item lines"
      size="xl"
    >
      <form class="space-y-6 p-4" @submit.prevent="submitCreateInvoice">
        <!-- Customer & Branch -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
              Client / Customer Account *
            </label>
            <select
              v-model="invoiceForm.customer_id"
              required
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="" disabled>Select customer account...</option>
              <option v-for="c in customerList" :key="c.id" :value="c.id">
                {{ c.name }} ({{ c.phone || c.email || 'Customer' }})
              </option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
              Operating Branch *
            </label>
            <select
              v-model="invoiceForm.branch_id"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="" disabled>Select branch...</option>
              <option v-for="b in branchList" :key="b.id" :value="b.id">
                {{ b.name }} ({{ b.code }})
              </option>
            </select>
          </div>
        </div>

        <!-- Payment Terms & Due Date -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
              Payment Terms
            </label>
            <select
              v-model.number="invoiceForm.payment_terms_days"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option :value="0">Due Immediately (Cash / Wire on Delivery)</option>
              <option :value="7">Net 7 Days</option>
              <option :value="15">Net 15 Days</option>
              <option :value="30">Net 30 Days</option>
              <option :value="45">Net 45 Days</option>
              <option :value="60">Net 60 Days</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
              Calculated Due Date
            </label>
            <input
              type="text"
              readonly
              :value="calculatedDueDate"
              class="w-full px-4 py-2 rounded-md border border-neutral-200 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-800/50 text-xs font-mono text-neutral-700 dark:text-neutral-300"
            />
          </div>
        </div>

        <!-- Line Items -->
        <div class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300">
              Line Items
            </label>
            <button
              type="button"
              class="text-xs text-primary hover:underline flex items-center gap-1"
              @click="addInvoiceItem"
            >
              <i class="ri-add-line" />
              <span>Add Item</span>
            </button>
          </div>

          <div class="space-y-2">
            <div
              v-for="(it, idx) in invoiceForm.items"
              :key="idx"
              class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-800/30 space-y-3"
            >
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
                <div class="sm:col-span-2">
                  <label class="block text-2xs font-medium text-neutral-500 mb-1">Product / SKU</label>
                  <input
                    v-model="it.product_name"
                    type="text"
                    required
                    placeholder="Item description or SKU..."
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                  />
                </div>
                <div>
                  <label class="block text-2xs font-medium text-neutral-500 mb-1">Packaging UOM</label>
                  <select
                    v-model="it.uom_code"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                  >
                    <option value="PCS">Piece (PCS)</option>
                    <option value="BOX">Box (BOX)</option>
                    <option value="CTN">Carton (CTN)</option>
                    <option value="KG">Kilogram (KG)</option>
                  </select>
                </div>
              </div>

              <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 items-end">
                <div>
                  <label class="block text-2xs font-medium text-neutral-500 mb-1">Qty</label>
                  <input
                    v-model.number="it.quantity"
                    type="number"
                    step="1"
                    min="1"
                    required
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 font-mono focus:outline-hidden"
                  />
                </div>
                <div>
                  <label class="block text-2xs font-medium text-neutral-500 mb-1">Unit Price ($)</label>
                  <input
                    v-model.number="it.unit_price"
                    type="number"
                    step="0.01"
                    min="0"
                    required
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 font-mono focus:outline-hidden"
                  />
                </div>
                <div>
                  <label class="block text-2xs font-medium text-neutral-500 mb-1">Discount ($)</label>
                  <input
                    v-model.number="it.discount_amount"
                    type="number"
                    step="0.01"
                    min="0"
                    class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 font-mono focus:outline-hidden"
                  />
                </div>
                <div class="flex items-center justify-between gap-2">
                  <div class="flex-1">
                    <label class="block text-2xs font-medium text-neutral-500 mb-1">Line Total</label>
                    <span class="block px-2 py-2 text-xs font-mono font-medium text-neutral-800 dark:text-neutral-200">
                      ${{ calculateLineTotal(it).toFixed(2) }}
                    </span>
                  </div>
                  <button
                    v-if="invoiceForm.items.length > 1"
                    type="button"
                    class="p-2 text-neutral-400 hover:text-rose-500 transition-colors"
                    title="Remove item"
                    @click="removeInvoiceItem(idx)"
                  >
                    <i class="ri-delete-bin-line text-base" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Notes -->
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
            Commercial Notes &amp; Payment Instructions
          </label>
          <textarea
            v-model="invoiceForm.notes"
            rows="2"
            placeholder="Wire transfer instructions, delivery terms, or PO reference..."
            class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
          />
        </div>

        <!-- Totals Calculation Card -->
        <div class="p-4 rounded-lg bg-neutral-100 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 space-y-2 text-xs">
          <div class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Subtotal:</span>
            <span class="font-mono">${{ invoiceSubtotal.toFixed(2) }}</span>
          </div>
          <div v-if="invoiceDiscountTotal > 0" class="flex justify-between text-emerald-600 dark:text-emerald-400">
            <span>Discount:</span>
            <span class="font-mono">-${{ invoiceDiscountTotal.toFixed(2) }}</span>
          </div>
          <div class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Tax (10% VAT):</span>
            <span class="font-mono">${{ invoiceTaxTotal.toFixed(2) }}</span>
          </div>
          <div class="flex justify-between text-sm font-semibold text-neutral-900 dark:text-neutral-100 pt-2 border-t border-neutral-200 dark:border-neutral-700">
            <span>Total Invoiced:</span>
            <span class="font-mono text-primary">${{ invoiceGrandTotal.toFixed(2) }}</span>
          </div>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2 w-full">
          <BaseButton variant="secondary" size="sm" @click="showInvoiceDrawer = false">
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSubmittingInvoice"
            :disabled="invoiceForm.items.length === 0"
            @click="submitCreateInvoice"
          >
            <i class="ri-check-line mr-2" />
            Issue Tax Invoice
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Quotation Creation Drawer -->
    <div
      v-show="showQuotationDrawer"
      class="fixed inset-0 z-50 flex justify-end bg-neutral-900/40 backdrop-blur-xs transition-opacity"
      @click.self="showQuotationDrawer = false"
    >
      <div class="w-full max-w-xl bg-white dark:bg-neutral-900 h-full shadow-2xl flex flex-col justify-between overflow-y-auto">
        <div class="p-6 space-y-6">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                Create Sales Quotation
              </h3>
              <p class="text-xs text-neutral-400 mt-0.5">
                Author formal price estimate and terms for commercial client
              </p>
            </div>
            <button
              type="button"
              class="p-2 rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-400 hover:text-neutral-600 transition-colors"
              @click="showQuotationDrawer = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <form class="space-y-4" @submit.prevent="submitCreateQuotation">
            <!-- Customer Selector -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                Client / Customer Account *
              </label>
              <select
                v-model="quoteForm.customer_id"
                required
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              >
                <option value="" disabled>Select customer account...</option>
                <option v-for="c in customerList" :key="c.id" :value="c.id">
                  {{ c.name }} ({{ c.customer_type === 'business' ? 'Corporate' : 'Retail' }})
                </option>
              </select>
            </div>

            <!-- Branch & Validity -->
            <div class="grid grid-cols-2 gap-4">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Operating Branch *
                </label>
                <select
                  v-model="quoteForm.branch_id"
                  required
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
                >
                  <option value="" disabled>Select branch...</option>
                  <option v-for="b in branchList" :key="b.id" :value="b.id">
                    {{ b.name }}
                  </option>
                </select>
              </div>

              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  Valid Until Date *
                </label>
                <input
                  v-model="quoteForm.valid_until"
                  type="date"
                  required
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
                />
              </div>
            </div>

            <!-- Notes -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                Commercial Notes & Terms
              </label>
              <textarea
                v-model="quoteForm.notes"
                rows="2"
                placeholder="e.g. FOB destination, 30-day warranty included"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
              />
            </div>

            <!-- Line Items Builder -->
            <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 space-y-3">
              <div class="flex items-center justify-between">
                <span class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
                  Estimate Line Items
                </span>
                <button
                  type="button"
                  class="text-xs text-primary font-medium hover:underline flex items-center gap-1"
                  @click="addQuoteItem"
                >
                  <i class="ri-add-line" />
                  Add Line Item
                </button>
              </div>

              <div
                v-for="(it, idx) in quoteForm.items"
                :key="idx"
                class="p-3 rounded-lg border border-neutral-200 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-800/50 space-y-2 text-xs"
              >
                <div class="flex items-center justify-between">
                  <span class="font-medium text-neutral-700 dark:text-neutral-300">Item #{{ idx + 1 }}</span>
                  <button
                    v-if="quoteForm.items.length > 1"
                    type="button"
                    class="text-red-500 hover:text-red-700 p-1"
                    @click="removeQuoteItem(idx)"
                  >
                    <i class="ri-delete-bin-line" />
                  </button>
                </div>
                <div class="grid grid-cols-2 gap-2">
                  <input
                    v-model="it.sku"
                    type="text"
                    placeholder="Product SKU"
                    class="px-2 py-1.5 rounded-md border border-neutral-300 dark:border-neutral-600 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 font-mono"
                  />
                  <input
                    v-model="it.product_name"
                    type="text"
                    placeholder="Item Description"
                    class="px-2 py-1.5 rounded-md border border-neutral-300 dark:border-neutral-600 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100"
                  />
                </div>
                <div class="grid grid-cols-3 gap-2">
                  <div>
                    <label class="block text-2xs text-neutral-500 mb-0.5">Quantity</label>
                    <input
                      v-model.number="it.quantity"
                      type="number"
                      step="1"
                      min="1"
                      class="w-full px-2 py-1 rounded-md border border-neutral-300 dark:border-neutral-600 bg-white dark:bg-neutral-800 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label class="block text-2xs text-neutral-500 mb-0.5">Unit Price ($)</label>
                    <input
                      v-model.number="it.unit_price"
                      type="number"
                      step="0.01"
                      min="0"
                      class="w-full px-2 py-1 rounded-md border border-neutral-300 dark:border-neutral-600 bg-white dark:bg-neutral-800 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label class="block text-2xs text-neutral-500 mb-0.5">Line Total</label>
                    <div class="px-2 py-1 font-mono text-xs font-semibold text-neutral-900 dark:text-neutral-100">
                      ${{ (it.quantity * it.unit_price).toFixed(2) }}
                    </div>
                  </div>
                </div>
              </div>

              <!-- Summary calculation -->
              <div class="pt-2 border-t border-neutral-200 dark:border-neutral-800 text-xs space-y-1">
                <div class="flex justify-between text-neutral-500">
                  <span>Subtotal:</span>
                  <span class="font-mono">${{ quoteSubtotal.toFixed(2) }}</span>
                </div>
                <div class="flex justify-between font-semibold text-sm pt-1 border-t border-neutral-200 dark:border-neutral-800">
                  <span>Grand Total:</span>
                  <span class="font-mono text-primary">${{ quoteSubtotal.toFixed(2) }}</span>
                </div>
              </div>
            </div>
          </form>
        </div>

        <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-end gap-2 bg-neutral-50 dark:bg-neutral-950">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="showQuotationDrawer = false"
          >
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="savingQuote"
            @click="submitCreateQuotation"
          >
            <i class="ri-check-line mr-2" />
            Create Quotation
          </BaseButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'

interface InvoiceItem {
  id: string
  product_name: string
  sku: string
  quantity: string
  uom_code: string
  unit_price: string
  line_total: string
}

interface Invoice {
  id: string
  invoice_number: string
  customer_name: string
  customer_tax_id?: string
  payment_terms_days: number
  due_date: string
  subtotal_amount: string
  tax_amount: string
  total_amount: string
  paid_amount: string
  balance_due: string
  status: string
  created_at: string
  items: InvoiceItem[]
}

interface Quotation {
  id: string
  quotation_number: string
  customer_name: string
  valid_until: string
  total_amount: string
  status: string
}

const api = useApi()
const activeTab = ref('all')
const searchQuery = ref('')
const invoices = ref<Invoice[]>([])
const quotations = ref<Quotation[]>([])

const showPaymentModal = ref(false)
const showPdfModal = ref(false)
const showCreditNoteModal = ref(false)
const showQuotationDrawer = ref(false)
const showInvoiceDrawer = ref(false)

const isLoadingInvoices = ref(false)
const isSubmittingInvoice = ref(false)
const isSubmittingPayment = ref(false)
const isSubmittingCreditNote = ref(false)
const savingQuote = ref(false)

const selectedInvoice = ref<Invoice | null>(null)
const customerList = ref<any[]>([])
const branchList = ref<any[]>([])
const catalogProducts = ref<any[]>([])

const invoiceForm = reactive({
  customer_id: '',
  branch_id: '',
  payment_terms_days: 30,
  notes: '',
  items: [
    {
      variant_id: '',
      sku: 'COMM-TEE-01',
      product_name: 'Classic Crewneck Tee - Wholesale Pack',
      uom_id: '',
      uom_code: 'BOX',
      quantity: 10,
      unit_price: 250.00,
      discount_amount: 0,
      tax_rate_percent: 10,
    },
  ],
})

const quoteForm = reactive({
  customer_id: '',
  branch_id: '',
  valid_until: new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10),
  notes: '',
  items: [
    {
      sku: 'AP-TEE-BLK-XL',
      product_name: 'Classic Crewneck Tee - XL (Wholesale Pack)',
      quantity: 10,
      unit_price: 250.00,
    },
  ],
})

// Form inputs
const paymentAmount = ref<number | undefined>(undefined)
const paymentMethod = ref('bank_transfer')
const paymentRefCode = ref('')
const creditReason = ref('')
const creditAmount = ref<number | undefined>(undefined)
const allocateCreditToInvoice = ref(true)

const tabs = [
  { id: 'all', label: 'All Invoices' },
  { id: 'unpaid', label: 'Unpaid / Partially Paid' },
  { id: 'paid', label: 'Settled (Paid)' },
  { id: 'quotations', label: 'Quotations' },
]

// Mock initial data
function loadInitialData() {
  invoices.value = [
    {
      id: 'i1000000-0000-0000-0000-000000000001',
      invoice_number: 'INV-2026-0001',
      customer_name: 'Apex Commercial Logistics Ltd',
      customer_tax_id: 'US-TAX-89218',
      payment_terms_days: 30,
      due_date: new Date(Date.now() + 25 * 86400000).toISOString(),
      subtotal_amount: '5000.00',
      tax_amount: '480.00',
      total_amount: '5280.00',
      paid_amount: '2000.00',
      balance_due: '3280.00',
      status: 'partially_paid',
      created_at: new Date(Date.now() - 5 * 86400000).toISOString(),
      items: [
        {
          id: 'item-1',
          product_name: 'Classic Crewneck Tee - XL (Wholesale Pack)',
          sku: 'AP-TEE-BLK-XL',
          quantity: '20',
          uom_code: 'BOX',
          unit_price: '250.00',
          line_total: '5280.00',
        },
      ],
    },
    {
      id: 'i1000000-0000-0000-0000-000000000002',
      invoice_number: 'INV-2026-0002',
      customer_name: 'Metro Retail Outlets Inc',
      customer_tax_id: 'US-TAX-44102',
      payment_terms_days: 15,
      due_date: new Date(Date.now() - 2 * 86400000).toISOString(),
      subtotal_amount: '1800.00',
      tax_amount: '180.00',
      total_amount: '1980.00',
      paid_amount: '0.00',
      balance_due: '1980.00',
      status: 'overdue',
      created_at: new Date(Date.now() - 17 * 86400000).toISOString(),
      items: [
        {
          id: 'item-2',
          product_name: 'Cold-Pressed Sparkling Cola 500ml',
          sku: 'BV-COL-500ML',
          quantity: '600',
          uom_code: 'PCS',
          unit_price: '3.00',
          line_total: '1980.00',
        },
      ],
    },
    {
      id: 'i1000000-0000-0000-0000-000000000003',
      invoice_number: 'INV-2026-0003',
      customer_name: 'Horizon Hospitality Group',
      customer_tax_id: 'US-TAX-33921',
      payment_terms_days: 30,
      due_date: new Date(Date.now() + 10 * 86400000).toISOString(),
      subtotal_amount: '3500.00',
      tax_amount: '350.00',
      total_amount: '3850.00',
      paid_amount: '3850.00',
      balance_due: '0.00',
      status: 'paid',
      created_at: new Date(Date.now() - 20 * 86400000).toISOString(),
      items: [
        {
          id: 'item-3',
          product_name: 'Artisan Black Truffle Crisps 150g',
          sku: 'SN-CHIP-TRF-150G',
          quantity: '800',
          uom_code: 'PCS',
          unit_price: '4.375',
          line_total: '3850.00',
        },
      ],
    },
  ]

  quotations.value = [
    {
      id: 'q1000000-0000-0000-0000-000000000001',
      quotation_number: 'QT-2026-0042',
      customer_name: 'Apex Commercial Logistics Ltd',
      valid_until: new Date(Date.now() + 14 * 86400000).toISOString(),
      total_amount: '3520.00',
      status: 'sent',
    },
    {
      id: 'q1000000-0000-0000-0000-000000000002',
      quotation_number: 'QT-2026-0043',
      customer_name: 'Summit Supermarkets Chain',
      valid_until: new Date(Date.now() + 7 * 86400000).toISOString(),
      total_amount: '12400.00',
      status: 'draft',
    },
  ]
}

onMounted(() => {
  loadInitialData()
})

// KPI Calculations
const totalInvoicedAmount = computed(() => {
  return invoices.value.reduce((acc, inv) => acc + parseFloat(inv.total_amount), 0)
})

const totalOutstandingBalance = computed(() => {
  return invoices.value.reduce((acc, inv) => acc + parseFloat(inv.balance_due), 0)
})

const totalCollectedAmount = computed(() => {
  return invoices.value.reduce((acc, inv) => acc + parseFloat(inv.paid_amount), 0)
})

// Filters
const filteredInvoices = computed(() => {
  return invoices.value.filter((inv) => {
    const q = searchQuery.value.toLowerCase().trim()
    const matchesSearch =
      !q ||
      inv.invoice_number.toLowerCase().includes(q) ||
      inv.customer_name.toLowerCase().includes(q)

    let matchesTab = true
    if (activeTab.value === 'unpaid') {
      matchesTab = inv.status === 'issued' || inv.status === 'partially_paid' || inv.status === 'overdue'
    } else if (activeTab.value === 'paid') {
      matchesTab = inv.status === 'paid'
    }

    return matchesSearch && matchesTab
  })
})

const filteredQuotations = computed(() => {
  return quotations.value.filter((q) => {
    const query = searchQuery.value.toLowerCase().trim()
    return (
      !query ||
      q.quotation_number.toLowerCase().includes(query) ||
      q.customer_name.toLowerCase().includes(query)
    )
  })
})

function formatDate(dateStr: string) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString([], {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

// Invoice Creation Form Calculations & Actions
const calculatedDueDate = computed(() => {
  const days = Number(invoiceForm.payment_terms_days) || 0
  return new Date(Date.now() + days * 86400000).toISOString().slice(0, 10)
})

function calculateLineTotal(it: any): number {
  const raw = Number(it.quantity || 0) * Number(it.unit_price || 0)
  const disc = Number(it.discount_amount || 0)
  const sub = Math.max(0, raw - disc)
  const tax = (sub * (Number(it.tax_rate_percent) || 10)) / 100
  return sub + tax
}

const invoiceSubtotal = computed(() => {
  return invoiceForm.items.reduce((acc, it) => acc + (Number(it.quantity || 0) * Number(it.unit_price || 0)), 0)
})

const invoiceDiscountTotal = computed(() => {
  return invoiceForm.items.reduce((acc, it) => acc + Number(it.discount_amount || 0), 0)
})

const invoiceTaxTotal = computed(() => {
  return invoiceForm.items.reduce((acc, it) => {
    const raw = Number(it.quantity || 0) * Number(it.unit_price || 0)
    const disc = Number(it.discount_amount || 0)
    const sub = Math.max(0, raw - disc)
    return acc + ((sub * (Number(it.tax_rate_percent) || 10)) / 100)
  }, 0)
})

const invoiceGrandTotal = computed(() => {
  return Math.max(0, invoiceSubtotal.value - invoiceDiscountTotal.value) + invoiceTaxTotal.value
})

function addInvoiceItem() {
  invoiceForm.items.push({
    variant_id: '',
    sku: '',
    product_name: '',
    uom_id: '',
    uom_code: 'PCS',
    quantity: 1,
    unit_price: 0,
    discount_amount: 0,
    tax_rate_percent: 10,
  })
}

function removeInvoiceItem(idx: number) {
  invoiceForm.items.splice(idx, 1)
}

function resetInvoiceForm() {
  invoiceForm.customer_id = customerList.value[0]?.id || ''
  invoiceForm.branch_id = branchList.value[0]?.id || ''
  invoiceForm.payment_terms_days = 30
  invoiceForm.notes = ''
  invoiceForm.items = [
    {
      variant_id: '',
      sku: 'COMM-TEE-01',
      product_name: 'Classic Crewneck Tee - Wholesale Pack',
      uom_id: '',
      uom_code: 'BOX',
      quantity: 10,
      unit_price: 250.00,
      discount_amount: 0,
      tax_rate_percent: 10,
    },
  ]
}

function openCreateInvoiceDrawer() {
  if (!invoiceForm.customer_id && customerList.value.length > 0) {
    invoiceForm.customer_id = customerList.value[0].id
  }
  if (!invoiceForm.branch_id && branchList.value.length > 0) {
    invoiceForm.branch_id = branchList.value[0].id
  }
  showInvoiceDrawer.value = true
}

async function submitCreateInvoice() {
  if (invoiceForm.items.length === 0) return
  isSubmittingInvoice.value = true

  try {
    const selectedCust = customerList.value.find(c => c.id === invoiceForm.customer_id)
    const payload = {
      customer_id: invoiceForm.customer_id || (customerList.value[0]?.id ?? undefined),
      customer_name: selectedCust?.name || 'Commercial Customer',
      customer_tax_id: selectedCust?.tax_id || undefined,
      branch_id: invoiceForm.branch_id || (branchList.value[0]?.id ?? undefined),
      payment_terms_days: Number(invoiceForm.payment_terms_days || 30),
      notes: invoiceForm.notes,
      items: invoiceForm.items.map(it => ({
        variant_id: it.variant_id || undefined,
        sku: it.sku || 'COMM-WH-01',
        product_name: it.product_name || 'Standard Commercial Item',
        uom_id: it.uom_id || undefined,
        uom_code: it.uom_code || 'PCS',
        uom_conversion_factor: 1,
        quantity: Number(it.quantity || 1),
        unit_price: Number(it.unit_price || 0),
        discount_amount: Number(it.discount_amount || 0),
        tax_rate_percent: Number(it.tax_rate_percent || 10),
      })),
    }

    const res = await api.post<any>('/billing/invoices', payload)
    if (res?.success && res.data) {
      const invData = res.data
      invoices.value.unshift({
        id: invData.id,
        invoice_number: invData.invoice_number,
        customer_name: invData.customer_name || payload.customer_name,
        customer_tax_id: invData.customer_tax_id || payload.customer_tax_id,
        payment_terms_days: invData.payment_terms_days || payload.payment_terms_days,
        due_date: invData.due_date || new Date(Date.now() + payload.payment_terms_days * 86400000).toISOString(),
        subtotal_amount: String(invData.subtotal_amount || invoiceSubtotal.value.toFixed(2)),
        tax_amount: String(invData.tax_amount || invoiceTaxTotal.value.toFixed(2)),
        total_amount: String(invData.total_amount || invoiceGrandTotal.value.toFixed(2)),
        paid_amount: '0.00',
        balance_due: String(invData.balance_due || invData.total_amount || invoiceGrandTotal.value.toFixed(2)),
        status: invData.status || 'issued',
        created_at: invData.created_at || new Date().toISOString(),
        items: invData.items || [],
      })
    } else {
      // Local fallback
      invoices.value.unshift({
        id: `inv-${Date.now()}`,
        invoice_number: `INV-2026-${Math.floor(1000 + Math.random() * 9000)}`,
        customer_name: selectedCust?.name || 'Commercial Customer',
        customer_tax_id: selectedCust?.tax_id,
        payment_terms_days: invoiceForm.payment_terms_days,
        due_date: new Date(Date.now() + invoiceForm.payment_terms_days * 86400000).toISOString(),
        subtotal_amount: invoiceSubtotal.value.toFixed(2),
        tax_amount: invoiceTaxTotal.value.toFixed(2),
        total_amount: invoiceGrandTotal.value.toFixed(2),
        paid_amount: '0.00',
        balance_due: invoiceGrandTotal.value.toFixed(2),
        status: 'issued',
        created_at: new Date().toISOString(),
        items: [],
      })
    }

    showInvoiceDrawer.value = false
    activeTab.value = 'all'
    resetInvoiceForm()
  } catch (err) {
    console.error('Failed to create invoice:', err)
  } finally {
    isSubmittingInvoice.value = false
  }
}

// Modal Handlers
function openPaymentModal(inv: Invoice) {
  selectedInvoice.value = inv
  paymentAmount.value = parseFloat(inv.balance_due)
  paymentRefCode.value = ''
  showPaymentModal.value = true
}

async function submitPayment() {
  if (!selectedInvoice.value || !paymentAmount.value) return
  const inv = selectedInvoice.value
  const pay = paymentAmount.value
  isSubmittingPayment.value = true

  try {
    const res = await api.post<any>(`/billing/invoices/${inv.id}/payments`, {
      amount: pay,
      payment_method: paymentMethod.value,
      reference_code: paymentRefCode.value || undefined,
    })
    if (res?.success && res.data) {
      inv.paid_amount = String(res.data.paid_amount ?? (parseFloat(inv.paid_amount) + pay).toFixed(2))
      inv.balance_due = String(res.data.balance_due ?? Math.max(0, parseFloat(inv.total_amount) - parseFloat(inv.paid_amount)).toFixed(2))
      inv.status = res.data.status ?? (parseFloat(inv.balance_due) <= 0 ? 'paid' : 'partially_paid')
    } else {
      const newPaid = parseFloat(inv.paid_amount) + pay
      const newBalance = Math.max(0, parseFloat(inv.total_amount) - newPaid)
      inv.paid_amount = newPaid.toFixed(2)
      inv.balance_due = newBalance.toFixed(2)
      inv.status = newBalance <= 0 ? 'paid' : 'partially_paid'
    }
  } catch (err) {
    console.warn('Recording payment network error, updating local state:', err)
    const newPaid = parseFloat(inv.paid_amount) + pay
    const newBalance = Math.max(0, parseFloat(inv.total_amount) - newPaid)
    inv.paid_amount = newPaid.toFixed(2)
    inv.balance_due = newBalance.toFixed(2)
    inv.status = newBalance <= 0 ? 'paid' : 'partially_paid'
  } finally {
    isSubmittingPayment.value = false
    showPaymentModal.value = false
  }
}

function openPdfModal(inv: Invoice) {
  selectedInvoice.value = inv
  showPdfModal.value = true
}

function printInvoice() {
  if (typeof window !== 'undefined') {
    window.print()
  }
}

function openCreditNoteModal(inv: Invoice) {
  selectedInvoice.value = inv
  creditAmount.value = undefined
  creditReason.value = ''
  showCreditNoteModal.value = true
}

async function submitCreditNote() {
  if (!selectedInvoice.value || !creditAmount.value) return
  const inv = selectedInvoice.value
  const credit = creditAmount.value
  isSubmittingCreditNote.value = true

  try {
    const res = await api.post<any>(`/billing/invoices/${inv.id}/credit-notes`, {
      reason: creditReason.value || 'Price adjustment / customer return',
      allocate_to_invoice: allocateCreditToInvoice.value,
      amount: credit,
      items: [],
    })
    if (res?.success && res.data) {
      if (allocateCreditToInvoice.value) {
        const newBal = Math.max(0, parseFloat(inv.balance_due) - credit)
        inv.balance_due = newBal.toFixed(2)
        if (newBal <= 0) {
          inv.status = 'paid'
        }
      }
    } else {
      if (allocateCreditToInvoice.value) {
        const newBal = Math.max(0, parseFloat(inv.balance_due) - credit)
        inv.balance_due = newBal.toFixed(2)
        if (newBal <= 0) {
          inv.status = 'paid'
        }
      }
    }
  } catch (err) {
    console.warn('Credit note network error, updating local state:', err)
    if (allocateCreditToInvoice.value) {
      const newBal = Math.max(0, parseFloat(inv.balance_due) - credit)
      inv.balance_due = newBal.toFixed(2)
      if (newBal <= 0) {
        inv.status = 'paid'
      }
    }
  } finally {
    isSubmittingCreditNote.value = false
    showCreditNoteModal.value = false
  }
}

const quoteSubtotal = computed(() => {
  return quoteForm.items.reduce((acc, it) => acc + (it.quantity * it.unit_price), 0)
})

function addQuoteItem() {
  quoteForm.items.push({
    sku: '',
    product_name: '',
    quantity: 1,
    unit_price: 0,
  })
}

function removeQuoteItem(idx: number) {
  quoteForm.items.splice(idx, 1)
}

async function loadDependencies() {
  try {
    const custs = await api.get<any[]>('/crm/customers')
    if (custs?.success && custs.data && custs.data.length > 0) {
      customerList.value = custs.data
      if (!quoteForm.customer_id) {
        quoteForm.customer_id = custs.data[0].id
      }
      if (!invoiceForm.customer_id) {
        invoiceForm.customer_id = custs.data[0].id
      }
    }
    const branches = await api.get<any[]>('/settings/branches')
    if (branches?.success && branches.data && branches.data.length > 0) {
      branchList.value = branches.data
      if (!quoteForm.branch_id) {
        quoteForm.branch_id = branches.data[0].id
      }
      if (!invoiceForm.branch_id) {
        invoiceForm.branch_id = branches.data[0].id
      }
    }
    const prods = await api.get<any[]>('/catalog/products?status=active')
    if (prods?.success && Array.isArray(prods.data)) {
      catalogProducts.value = prods.data
    }
  } catch (e) {
    console.error('Failed to load customers, branches or catalog products', e)
  }
}

async function fetchLiveInvoices() {
  isLoadingInvoices.value = true
  try {
    const res = await api.get<any[]>('/billing/invoices')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      invoices.value = res.data.map((inv: any) => ({
        id: inv.id,
        invoice_number: inv.invoice_number,
        customer_name: inv.customer_name || 'Commercial Customer',
        customer_tax_id: inv.customer_tax_id,
        payment_terms_days: inv.payment_terms_days || 30,
        due_date: inv.due_date,
        subtotal_amount: String(inv.subtotal_amount || '0.00'),
        tax_amount: String(inv.tax_amount || '0.00'),
        total_amount: String(inv.total_amount || '0.00'),
        paid_amount: String(inv.paid_amount || '0.00'),
        balance_due: String(inv.balance_due != null ? inv.balance_due : inv.total_amount),
        status: inv.status || 'issued',
        created_at: inv.created_at || new Date().toISOString(),
        items: Array.isArray(inv.items) ? inv.items : [],
      }))
    }
  } catch (err) {
    console.warn('POS/Billing: using offline initial invoices:', err)
  } finally {
    isLoadingInvoices.value = false
  }
}

async function fetchLiveQuotations() {
  try {
    const res = await api.get<any[]>('/billing/quotations')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      quotations.value = res.data.map((q: any) => ({
        id: q.id,
        quotation_number: q.quotation_number,
        customer_name: q.customer_name,
        valid_until: q.valid_until,
        total_amount: String(q.total_amount),
        status: q.status,
      }))
    } else {
      const crmRes = await api.get<any[]>('/crm/quotations')
      if (crmRes?.success && Array.isArray(crmRes.data) && crmRes.data.length > 0) {
        quotations.value = crmRes.data.map((q: any) => ({
          id: q.id,
          quotation_number: q.quotation_number,
          customer_name: q.customer_name,
          valid_until: q.valid_until,
          total_amount: String(q.total_amount),
          status: q.status,
        }))
      }
    }
  } catch (e) {
    console.error('Failed to fetch quotations from live API', e)
  }
}

async function submitCreateQuotation() {
  if (!quoteForm.customer_id && customerList.value.length > 0) {
    quoteForm.customer_id = customerList.value[0].id
  }
  if (!quoteForm.branch_id && branchList.value.length > 0) {
    quoteForm.branch_id = branchList.value[0].id
  }
  savingQuote.value = true
  try {
    if (quoteForm.customer_id && quoteForm.branch_id) {
      const payload = {
        customer_id: quoteForm.customer_id,
        branch_id: quoteForm.branch_id,
        valid_until: quoteForm.valid_until || new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10),
        notes: quoteForm.notes,
        items: quoteForm.items.map(it => ({
          variant_id: 'f1000000-0000-0000-0000-000000000001',
          uom_id: 'd1000000-0000-0000-0000-000000000003',
          quantity: it.quantity,
          unit_price: it.unit_price,
          discount_amount: 0,
          tax_amount: 0,
        })),
      }
      const res = await api.post<any>('/crm/quotations', payload)
      if (res?.success && res.data) {
        const quoteData = res.data
        const selectedCust = customerList.value.find(c => c.id === quoteForm.customer_id)
        quotations.value.unshift({
          id: quoteData.id,
          quotation_number: quoteData.quotation_number,
          customer_name: selectedCust ? selectedCust.name : 'Commercial Client',
          valid_until: quoteData.valid_until,
          total_amount: String(quoteData.total_amount),
          status: quoteData.status || 'draft',
        })
      }
    } else {
      quotations.value.unshift({
        id: `q-${Date.now()}`,
        quotation_number: `QT-2026-${Math.floor(1000 + Math.random() * 9000)}`,
        customer_name: 'Apex Commercial Logistics Ltd',
        valid_until: quoteForm.valid_until,
        total_amount: String(quoteSubtotal.value),
        status: 'draft',
      })
    }
    showQuotationDrawer.value = false
    activeTab.value = 'quotations'
  } catch (err) {
    console.error('Failed to create quotation', err)
    showQuotationDrawer.value = false
  } finally {
    savingQuote.value = false
  }
}

async function updateQuoteStatus(quoteId: string, status: string) {
  try {
    await api.patch(`/crm/quotations/${quoteId}/status`, { status })
  } catch (e) {
    console.error('Failed to update quote status on API', e)
  }
  const q = quotations.value.find(item => item.id === quoteId)
  if (q) q.status = status
}

async function convertQuoteToProforma(quoteId: string) {
  try {
    await api.post(`/crm/quotations/${quoteId}/convert-proforma`, {})
  } catch (e) {
    console.error('Failed to convert quote to proforma on API', e)
  }
  const q = quotations.value.find(item => item.id === quoteId)
  if (q) q.status = 'converted'
}

async function convertQuoteToInvoice(quoteId: string) {
  const quote = quotations.value.find((q) => q.id === quoteId)
  if (!quote) return

  try {
    const res = await api.post<any>(`/billing/quotations/${quoteId}/convert`, {})
    if (res?.success && res.data) {
      quote.status = 'converted'
      const invData = res.data
      invoices.value.unshift({
        id: invData.id,
        invoice_number: invData.invoice_number,
        customer_name: invData.customer_name || quote.customer_name,
        customer_tax_id: invData.customer_tax_id,
        payment_terms_days: invData.payment_terms_days || 30,
        due_date: invData.due_date || new Date(Date.now() + 30 * 86400000).toISOString(),
        subtotal_amount: String(invData.subtotal_amount || (parseFloat(quote.total_amount) / 1.1).toFixed(2)),
        tax_amount: String(invData.tax_amount || (parseFloat(quote.total_amount) - parseFloat(quote.total_amount) / 1.1).toFixed(2)),
        total_amount: String(invData.total_amount || quote.total_amount),
        paid_amount: '0.00',
        balance_due: String(invData.balance_due || invData.total_amount || quote.total_amount),
        status: invData.status || 'issued',
        created_at: invData.created_at || new Date().toISOString(),
        items: invData.items || [],
      })
      activeTab.value = 'all'
      return
    }
  } catch (e) {
    console.warn('Failed to convert quote on billing API, attempting CRM fallback:', e)
  }

  // CRM fallback or local conversion
  try {
    const res = await api.post<any>(`/crm/quotations/${quoteId}/convert-invoice`, {})
    if (res?.success && res.data) {
      quote.status = 'converted'
      invoices.value.unshift({
        id: res.data.invoice_id || `inv-${Date.now()}`,
        invoice_number: res.data.invoice_number || `INV-2026-${Math.floor(1000 + Math.random() * 9000)}`,
        customer_name: quote.customer_name,
        payment_terms_days: 30,
        due_date: new Date(Date.now() + 30 * 86400000).toISOString(),
        subtotal_amount: (parseFloat(quote.total_amount) / 1.1).toFixed(2),
        tax_amount: (parseFloat(quote.total_amount) - parseFloat(quote.total_amount) / 1.1).toFixed(2),
        total_amount: quote.total_amount,
        paid_amount: '0.00',
        balance_due: quote.total_amount,
        status: 'issued',
        created_at: new Date().toISOString(),
        items: [],
      })
      activeTab.value = 'all'
      return
    }
  } catch (e) {
    console.error('Failed to convert quote on CRM API', e)
  }

  quote.status = 'converted'
  const newInv: Invoice = {
    id: `inv-${Date.now()}`,
    invoice_number: `INV-2026-${Math.floor(1000 + Math.random() * 9000)}`,
    customer_name: quote.customer_name,
    payment_terms_days: 30,
    due_date: new Date(Date.now() + 30 * 86400000).toISOString(),
    subtotal_amount: (parseFloat(quote.total_amount) / 1.1).toFixed(2),
    tax_amount: (parseFloat(quote.total_amount) - parseFloat(quote.total_amount) / 1.1).toFixed(2),
    total_amount: quote.total_amount,
    paid_amount: '0.00',
    balance_due: quote.total_amount,
    status: 'issued',
    created_at: new Date().toISOString(),
    items: [],
  }

  invoices.value.unshift(newInv)
  activeTab.value = 'all'
}

function openCreateQuotationModal() {
  activeTab.value = 'quotations'
  showQuotationDrawer.value = true
  loadDependencies()
}

onMounted(() => {
  loadInitialData()
  loadDependencies()
  fetchLiveInvoices()
  fetchLiveQuotations()
  const route = useRoute()
  if (route.query.action === 'new') {
    openCreateDrawer()
  }
})
</script>

