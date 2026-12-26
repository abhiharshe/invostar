<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          {{ heading.title }}
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          {{ heading.subtitle }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton
          v-if="isQuotations"
          variant="primary"
          size="sm"
          @click="openCreateQuotationModal"
        >
          <i class="ri-file-add-line mr-2" />
          New Quotation
        </BaseButton>
        <BaseButton
          v-if="isInvoices"
          v-can="'invoicing:payment:record'"
          variant="secondary"
          size="sm"
          data-testid="allocate-payment"
          @click="showAllocateDrawer = true"
        >
          <i class="ri-wallet-3-line mr-2" />
          Allocate Payment
        </BaseButton>
        <BaseButton
          v-if="isInvoices"
          variant="primary"
          size="sm"
          @click="openCreateInvoiceDrawer"
        >
          <i class="ri-add-line mr-2" />
          Create Tax Invoice
        </BaseButton>
      </div>
    </div>

    <div
      v-if="pageError"
      role="alert"
      class="flex items-start justify-between gap-4 p-4 rounded-md border border-status-danger text-xs text-neutral-700 dark:text-neutral-300"
    >
      <span class="flex items-start gap-2">
        <i class="ri-error-warning-line text-status-danger" />
        {{ pageError }}
      </span>
      <button type="button" title="Dismiss" @click="pageError = ''">
        <i class="ri-close-line" />
      </button>
    </div>

    <!-- Financial KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
      <BaseCard v-if="isInvoices" class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total B2B Invoiced</span>
          <i class="ri-wallet-3-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ money(totalInvoicedAmount) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Active commercial receivables</span>
      </BaseCard>

      <BaseCard v-if="isInvoices" class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Outstanding AR Balance</span>
          <i class="ri-time-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          {{ money(totalOutstandingBalance) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Awaiting customer wire transfer</span>
      </BaseCard>

      <BaseCard v-if="isInvoices" class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Total Collected</span>
          <i class="ri-checkbox-circle-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-emerald-600 dark:text-emerald-400">
          {{ money(totalCollectedAmount) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Settled & cleared funds</span>
      </BaseCard>

      <BaseCard v-if="isProformas" class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Open Proformas</span>
          <i class="ri-file-paper-2-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ openProformaCount }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Awaiting advance or finalization</span>
      </BaseCard>

      <BaseCard v-if="isQuotations" class="p-4 flex flex-col justify-between">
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
        <div v-if="tabs.length" class="flex items-center gap-2 overflow-x-auto w-full sm:w-auto">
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
        <div class="relative w-full sm:w-72 sm:ml-auto">
          <i class="ri-search-line absolute left-4 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Search by doc # or customer..."
            class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
          />
        </div>
      </div>

      <CreditNotesLedger v-if="activeTab === 'credit_notes'" :search="searchQuery" :refresh-key="creditNoteRefresh" />

      <DeliveryChallansTab
        v-else-if="activeTab === 'challans'"
        :search="searchQuery"
        :customers="customerList"
        :invoices="invoices"
        :product-choices="productChoices"
      />

      <!-- Invoices / Quotations Table -->
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Document #</th>
              <th class="py-2 px-4">Customer Name</th>
              <th class="py-2 px-4">{{ activeTab === 'quotations' ? 'Valid Until' : activeTab === 'proformas' ? 'Quotation #' : 'Due Date' }}</th>
              <th class="py-2 px-4 text-right">Total Amount</th>
              <th v-if="activeTab !== 'quotations'" class="py-2 px-4 text-right">Balance Due</th>
              <th class="py-2 px-4 text-center">Status</th>
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <!-- Proforma Invoices View -->
            <template v-if="activeTab === 'proformas'">
              <tr v-if="filteredProformas.length === 0">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  No proforma invoices found. Convert a quotation to create a proforma invoice.
                </td>
              </tr>
              <tr
                v-for="p in filteredProformas"
                :key="p.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ p.proforma_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ p.customer_name || '-' }}
                </td>
                <td class="py-4 px-4 font-mono text-neutral-500">
                  {{ p.quotation_number || '-' }}
                </td>
                <td class="py-4 px-4 text-right font-mono font-medium text-neutral-900 dark:text-neutral-100">
                  {{ money(p.total_amount, p.currency_code) }}
                </td>
                <td class="py-4 px-4 text-right font-mono">
                  <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ money(p.balance_due, p.currency_code) }}</span>
                  <span v-if="parseFloat(p.advance_paid_amount) > 0" class="block text-xs text-emerald-600 dark:text-emerald-400">
                    Adv: {{ money(p.advance_paid_amount, p.currency_code) }}
                  </span>
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge :variant="statusBadgeVariant(p.status)">
                    {{ p.status.replace('_', ' ') }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <div class="flex items-center justify-end gap-2">
                    <button
                      v-if="p.status !== 'finalized' && parseFloat(p.balance_due) > 0 && p.quotation_id"
                      type="button"
                      class="px-2 py-1 rounded bg-emerald-50 text-emerald-700 hover:bg-emerald-100 dark:bg-emerald-950/40 dark:text-emerald-400 text-xs font-medium transition-colors"
                      title="Record Advance Payment"
                      @click="openProformaAdvanceModal(p)"
                    >
                      Advance
                    </button>
                    <button
                      v-if="p.status !== 'finalized' && p.quotation_id"
                      type="button"
                      class="px-2 py-1 rounded bg-primary-surface text-primary hover:bg-primary hover:text-white dark:bg-primary/20 dark:hover:bg-primary text-xs font-medium transition-colors"
                      title="Finalize to Commercial Tax Invoice"
                      @click="finalizeProforma(p)"
                    >
                      Finalize
                    </button>
                  </div>
                </td>
              </tr>
            </template>

            <!-- Quotations View -->
            <template v-else-if="activeTab === 'quotations'">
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
                  {{ money(q.total_amount, q.currency_code) }}
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="q.status === 'converted' ? 'primary' : q.status === 'accepted' ? 'success' : q.status === 'sent' ? 'warning' : q.status === 'rejected' ? 'danger' : 'neutral'"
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
                      v-if="q.status === 'draft' || q.status === 'sent'"
                      type="button"
                      data-testid="edit-quotation"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Edit Quotation"
                      @click="openEditQuotationDrawer(q)"
                    >
                      Edit
                    </button>
                    <button
                      v-if="q.status === 'draft' || q.status === 'sent'"
                      type="button"
                      data-testid="reject-quotation"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Mark Rejected by Client"
                      @click="updateQuoteStatus(q.id, 'rejected')"
                    >
                      Reject
                    </button>
                    <button
                      v-if="q.status === 'draft' || q.status === 'sent'"
                      type="button"
                      data-testid="expire-quotation"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Mark Expired"
                      @click="updateQuoteStatus(q.id, 'expired')"
                    >
                      Expire
                    </button>
                    <button
                      v-if="q.status === 'rejected' || q.status === 'expired'"
                      type="button"
                      data-testid="reopen-quotation"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Reopen as Draft"
                      @click="updateQuoteStatus(q.id, 'draft')"
                    >
                      Reopen
                    </button>
                    <button
                      type="button"
                      data-testid="print-quotation"
                      class="px-2 py-1 rounded-md text-neutral-500 hover:text-primary transition-colors"
                      title="View & Print Quotation"
                      @click="openQuotationPreview(q)"
                    >
                      <i class="ri-printer-line text-base" />
                    </button>
                    <button
                      v-if="canConvertQuote(q.status)"
                      type="button"
                      class="px-2 py-1 rounded-md bg-neutral-200 dark:bg-neutral-700 hover:bg-neutral-300 dark:hover:bg-neutral-600 text-neutral-800 dark:text-neutral-200 text-2xs font-medium transition-colors"
                      title="Convert to Proforma Invoice"
                      @click="convertQuoteToProforma(q.id)"
                    >
                      To Proforma
                    </button>
                    <button
                      v-if="canConvertQuote(q.status)"
                      type="button"
                      class="px-2 py-1 rounded-md bg-primary hover:bg-primary-hover text-white text-2xs font-medium transition-colors"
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
                  {{ money(inv.total_amount, inv.currency_code) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium">
                  <span :class="parseFloat(inv.balance_due) > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-neutral-400'">
                    {{ money(inv.balance_due, inv.currency_code) }}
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
                        : inv.status === 'cancelled'
                        ? 'neutral'
                        : 'primary'
                    "
                    size="sm"
                  >
                    {{ inv.status === 'cancelled' ? 'void' : inv.status.replace('_', ' ') }}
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

                    <!-- Edit: only while nothing has been paid against the invoice -->
                    <button
                      v-if="inv.status !== 'cancelled' && parseFloat(inv.paid_amount) === 0"
                      v-can="'invoicing:invoice:create'"
                      type="button"
                      class="p-2 rounded-md text-neutral-500 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                      title="Edit Invoice"
                      data-testid="edit-invoice"
                      @click="openEditInvoiceDrawer(inv)"
                    >
                      <i class="ri-edit-line text-base" />
                    </button>

                    <!-- Void: only while nothing has been paid against the invoice -->
                    <button
                      v-if="inv.status !== 'cancelled' && parseFloat(inv.paid_amount) === 0"
                      v-can="'invoicing:invoice:cancel'"
                      type="button"
                      class="p-2 rounded-md text-neutral-500 hover:text-status-danger hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                      title="Void Invoice"
                      @click="voidTarget = inv"
                    >
                      <i class="ri-forbid-line text-base" />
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
            <i class="ri-wallet-3-line text-lg" />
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
                {{ money(selectedInvoice.balance_due) }}
              </span>
            </div>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">{{ withCurrency('Payment Amount') }}</label>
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
              <option value="store_credit">Store Credit</option>
            </select>
            <p v-if="selectedInvoiceCustomerStoreCredit > 0" class="mt-2 text-xs text-emerald-600 dark:text-emerald-400 font-mono">
              Available Store Credit: {{ money(selectedInvoiceCustomerStoreCredit) }}
            </p>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Settlement FX Rate ({{ selectedInvoice.currency_code || 'USD' }} → Base)</label>
            <input
              v-model.number="paymentExchangeRate"
              type="number"
              step="0.000001"
              min="0.000001"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
            <p v-if="estimatedPaymentFxDiff !== 0" class="mt-2 text-xs font-mono" :class="estimatedPaymentFxDiff > 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-status-danger'">
              Realized FX {{ estimatedPaymentFxDiff > 0 ? 'Gain' : 'Loss' }}: {{ money(Math.abs(estimatedPaymentFxDiff)) }}
            </p>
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

          <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>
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

    <!-- Modal: Record Proforma Advance Payment -->
    <div
      v-if="showProformaAdvanceModal && selectedProforma"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/50 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl overflow-hidden">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-bank-card-line text-lg" />
            <h3 class="text-sm font-semibold">Record Proforma Advance</h3>
          </div>
          <button type="button" class="text-white/80 hover:text-white" @click="showProformaAdvanceModal = false">
            <i class="ri-close-line text-lg" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
            <div class="text-xs text-neutral-500">Proforma #</div>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 font-mono">
              {{ selectedProforma.proforma_number }} &bull; {{ selectedProforma.customer_name }}
            </div>
            <div class="mt-2 flex justify-between text-xs font-mono">
              <span class="text-neutral-500">Remaining Balance:</span>
              <span class="font-semibold text-amber-600 dark:text-amber-400">
                {{ money(selectedProforma.balance_due) }}
              </span>
            </div>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">{{ withCurrency('Advance Amount') }}</label>
            <input
              v-model.number="proformaAdvanceAmount"
              type="number"
              step="0.01"
              :max="parseFloat(selectedProforma.balance_due)"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-sm font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Instrument</label>
            <select
              v-model="proformaAdvanceMethod"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="bank_transfer">Wire / ACH Bank Transfer</option>
              <option value="cheque">Physical Cheque</option>
              <option value="card">Corporate Card</option>
              <option value="cash">Cash Settlement</option>
            </select>
          </div>

          <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showProformaAdvanceModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!proformaAdvanceAmount || proformaAdvanceAmount <= 0 || isSubmittingProformaAdvance"
            class="px-4 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitProformaAdvance"
          >
            Record Advance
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
        <div id="invoice-print" data-print-area class="p-8 overflow-y-auto max-h-[75vh] space-y-6 text-neutral-800 dark:text-neutral-200 bg-white dark:bg-neutral-950">
          <div
            v-if="selectedInvoice.status === 'cancelled'"
            class="p-4 rounded-lg border-2 border-status-danger text-center text-base font-semibold uppercase tracking-widest text-status-danger"
          >
            Void
          </div>

          <!-- Branded Top Header Band -->
          <div class="p-6 rounded-lg bg-primary text-white flex items-start justify-between">
            <DocumentBrand />

            <div class="text-right">
              <span class="text-xs uppercase tracking-widest text-white/70 block">Tax Invoice</span>
              <span class="text-xl font-mono font-semibold">{{ selectedInvoice.invoice_number }}</span>
              <div class="text-xs text-white/80 mt-1">Issue Date: {{ formatDate(selectedInvoice.created_at) }}</div>
              <div class="text-xs text-white/80">Due Date: {{ formatDate(selectedInvoice.due_date) }}</div>
            </div>
          </div>

          <!-- Customer Billed-To and Shipping Details -->
          <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-900/50 text-xs">
            <div>
              <span class="font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Billed To:</span>
              <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ selectedInvoice.customer_name }}</div>
              <div class="text-neutral-500 mt-1">Customer Tax ID: {{ selectedInvoice.customer_tax_id || 'N/A' }}</div>
              <div class="text-neutral-500">Terms: Net-{{ selectedInvoice.payment_terms_days }} Days</div>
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
                  <td class="py-2 px-4 text-right font-mono">{{ money(it.unit_price, selectedInvoice.currency_code) }}</td>
                  <td class="py-2 px-4 text-right font-mono font-medium">{{ money(it.line_total, selectedInvoice.currency_code) }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Financial Settlement & Bank Details -->
          <div class="grid grid-cols-2 gap-6 pt-4 border-t border-neutral-200 dark:border-neutral-800">
            <div>
              <div v-if="branding.data.payment_instructions" class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 text-xs space-y-2">
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">Payment Instructions:</span>
                <div class="whitespace-pre-line">{{ branding.data.payment_instructions }}</div>
              </div>
            </div>

            <!-- Totals & Balance Due -->
            <div class="space-y-2 text-xs">
              <div class="flex justify-between text-neutral-500">
                <span>Subtotal:</span>
                <span class="font-mono">{{ money(selectedInvoice.subtotal_amount, selectedInvoice.currency_code) }}</span>
              </div>
              <div class="flex justify-between text-neutral-500">
                <span>Tax:</span>
                <span class="font-mono">{{ money(selectedInvoice.tax_amount, selectedInvoice.currency_code) }}</span>
              </div>
              <div class="flex justify-between font-semibold text-sm pt-2 border-t border-neutral-200 dark:border-neutral-800">
                <span>Total Amount:</span>
                <span class="font-mono">{{ money(selectedInvoice.total_amount, selectedInvoice.currency_code) }}</span>
              </div>
              <div class="flex justify-between text-emerald-600 font-medium">
                <span>Payments Received:</span>
                <span class="font-mono">-{{ money(selectedInvoice.paid_amount, selectedInvoice.currency_code) }}</span>
              </div>
              <div v-if="creditApplied(selectedInvoice) > 0" class="flex justify-between text-neutral-500">
                <span>Credit Notes Applied:</span>
                <span class="font-mono">-{{ money(creditApplied(selectedInvoice), selectedInvoice.currency_code) }}</span>
              </div>
              <div class="flex justify-between text-base font-semibold text-primary pt-2 border-t border-neutral-200 dark:border-neutral-800">
                <span>Balance Due:</span>
                <span class="font-mono">{{ money(selectedInvoice.balance_due, selectedInvoice.currency_code) }}</span>
              </div>
            </div>
          </div>

          <!-- Payment History -->
          <div class="space-y-2 text-xs">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">Payment History</span>
            <BaseSkeleton v-if="isLoadingDetail" class="h-8 w-full" />
            <p v-else-if="detailError" role="alert" class="text-status-danger">{{ detailError }}</p>
            <p v-else-if="selectedInvoice.payments.length === 0" class="text-neutral-500">
              No payments recorded.
            </p>
            <div v-else class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
              <table class="w-full text-left">
                <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
                  <tr>
                    <th class="py-2 px-4 font-semibold">Date</th>
                    <th class="py-2 px-4 font-semibold">Payment #</th>
                    <th class="py-2 px-4 font-semibold">Method</th>
                    <th class="py-2 px-4 font-semibold">Reference</th>
                    <th class="py-2 px-4 font-semibold text-right">Amount</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                  <tr v-for="pay in selectedInvoice.payments" :key="pay.id">
                    <td class="py-2 px-4">{{ formatDate(pay.payment_date) }}</td>
                    <td class="py-2 px-4 font-mono">{{ pay.payment_number }}</td>
                    <td class="py-2 px-4 capitalize">{{ pay.payment_method.replace('_', ' ') }}</td>
                    <td class="py-2 px-4 font-mono">{{ pay.reference_code || '-' }}</td>
                    <td class="py-2 px-4 font-mono text-right">{{ money(pay.amount, selectedInvoice.currency_code) }}</td>
                  </tr>
                </tbody>
              </table>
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

    <!-- Issue Credit Note: item returns, inventory action and settlement -->
    <CreditNoteDrawer v-model="showCreditNoteModal" :invoice="selectedInvoice" @saved="onCreditNoteSaved" />

    <BaseConfirmDialog
      :model-value="voidTarget !== null"
      title="Void this invoice?"
      :message="`${voidTarget?.invoice_number} for ${voidTarget?.customer_name} will be marked void and its ledger entries reversed. This cannot be undone.`"
      confirm-text="Void Invoice"
      :loading="isVoiding"
      @update:model-value="(open: boolean) => { if (!open) voidTarget = null }"
      @cancel="voidTarget = null"
      @confirm="voidInvoice"
    />

    <AllocatePaymentDrawer
      v-model="showAllocateDrawer"
      :invoices="invoices"
      :customers="customerList"
      @saved="fetchLiveInvoices"
    />

    <!-- Invoice Creation Drawer -->
    <BaseDrawer
      v-model="showInvoiceDrawer"
      :title="editingInvoice ? `Edit Invoice ${editingInvoice.invoice_number}` : 'Create Commercial Tax Invoice'"
      :subtitle="editingInvoice
        ? 'Saving reverses what this invoice booked and books the new lines in its place'
        : 'Author a new B2B commercial invoice with customer, payment terms, and item lines'"
      size="xl"
    >
      <form class="space-y-6 p-4" @submit.prevent="submitCreateInvoice">
        <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>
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
              :disabled="!!editingInvoice"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option value="" disabled>Select branch...</option>
              <option v-for="b in branchList" :key="b.id" :value="b.id">
                {{ b.name }} ({{ b.code }})
              </option>
            </select>
          </div>
        </div>

        <!-- Currency & FX Rate -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">Currency</label>
            <select
              v-model="invoiceForm.currency_code"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            >
              <option v-for="c in currencyOptions" :key="c" :value="c">{{ c }}</option>
            </select>
          </div>
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">Exchange Rate (to Base)</label>
            <input
              v-model.number="invoiceForm.exchange_rate"
              type="number"
              step="0.000001"
              min="0.000001"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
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
            <SalesLineEditor
              v-for="(it, idx) in invoiceForm.items"
              :key="idx"
              :line="it"
              :options="productChoices"
              :can-remove="invoiceForm.items.length > 1"
              @select="(id: string) => selectProduct(it, id)"
              @search="searchProducts"
              @remove="removeInvoiceItem(idx)"
            />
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
            <span class="font-mono">{{ money(invoiceSubtotal, invoiceForm.currency_code) }}</span>
          </div>
          <div v-if="invoiceDiscountTotal > 0" class="flex justify-between text-emerald-600 dark:text-emerald-400">
            <span>Discount:</span>
            <span class="font-mono">-{{ money(invoiceDiscountTotal, invoiceForm.currency_code) }}</span>
          </div>
          <div class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Tax:</span>
            <span class="font-mono">{{ money(invoiceTaxTotal, invoiceForm.currency_code) }}</span>
          </div>
          <div class="flex justify-between text-sm font-semibold text-neutral-900 dark:text-neutral-100 pt-2 border-t border-neutral-200 dark:border-neutral-700">
            <span>Total Invoiced:</span>
            <span class="font-mono text-primary">{{ money(invoiceGrandTotal, invoiceForm.currency_code) }}</span>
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
            {{ editingInvoice ? 'Save Changes' : 'Issue Tax Invoice' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Quotation preview / print -->
    <div
      v-if="quotationPreview"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
      @click.self="quotationPreview = null"
    >
      <div class="w-full max-w-2xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl overflow-hidden flex flex-col">
        <div class="px-4 py-2 bg-neutral-800 text-white flex items-center justify-between text-xs font-medium">
          <span>Quotation Preview</span>
          <button type="button" title="Close" @click="quotationPreview = null">
            <i class="ri-close-line text-base" />
          </button>
        </div>
        <div id="quotation-print" data-print-area data-testid="quotation-preview" class="p-8 overflow-y-auto max-h-[75vh] space-y-6 text-neutral-800 dark:text-neutral-200 bg-white dark:bg-neutral-950">
          <div class="p-6 rounded-lg bg-primary text-white flex items-start justify-between">
            <DocumentBrand />
            <div class="text-right">
              <span class="text-xs uppercase tracking-widest text-white/70 block">Quotation</span>
              <span class="text-xl font-mono font-semibold">{{ quotationPreview.quotation_number }}</span>
              <div class="text-xs text-white/80 mt-1">Valid until: {{ formatDate(quotationPreview.valid_until) }}</div>
              <div class="text-xs text-white/80 capitalize">Status: {{ quotationPreview.status }}</div>
            </div>
          </div>
          <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 text-xs">
            <span class="font-semibold text-neutral-500 uppercase tracking-wider block mb-1">Prepared For:</span>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ quotationPreview.customer_name }}</div>
            <div v-if="quotationPreview.branch_name" class="text-neutral-500 mt-1">Branch: {{ quotationPreview.branch_name }}</div>
          </div>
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
                <tr v-for="it in quotationPreview.items" :key="it.id">
                  <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">{{ it.variant_name }}</td>
                  <td class="py-2 px-4 font-mono text-neutral-500">{{ it.sku }}</td>
                  <td class="py-2 px-4 text-center font-mono">{{ it.quantity }} ({{ it.uom_code }})</td>
                  <td class="py-2 px-4 text-right font-mono">{{ money(it.unit_price, quotationPreview.currency_code) }}</td>
                  <td class="py-2 px-4 text-right font-mono font-medium">{{ money(it.line_total, quotationPreview.currency_code) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="ml-auto max-w-xs space-y-2 text-xs">
            <div class="flex justify-between text-neutral-500">
              <span>Subtotal:</span>
              <span class="font-mono">{{ money(quotationPreview.subtotal_amount, quotationPreview.currency_code) }}</span>
            </div>
            <div v-if="Number(quotationPreview.discount_amount) > 0" class="flex justify-between text-neutral-500">
              <span>Discount:</span>
              <span class="font-mono">-{{ money(quotationPreview.discount_amount, quotationPreview.currency_code) }}</span>
            </div>
            <div class="flex justify-between text-neutral-500">
              <span>Tax:</span>
              <span class="font-mono">{{ money(quotationPreview.tax_amount, quotationPreview.currency_code) }}</span>
            </div>
            <div class="flex justify-between text-base font-semibold text-primary pt-2 border-t border-neutral-200 dark:border-neutral-800">
              <span>Total:</span>
              <span class="font-mono">{{ money(quotationPreview.total_amount, quotationPreview.currency_code) }}</span>
            </div>
          </div>
          <div v-if="quotationPreview.notes" class="text-xs text-neutral-500 border-t border-neutral-200 dark:border-neutral-800 pt-4">
            <span class="font-semibold uppercase tracking-wider block mb-1">Terms &amp; Notes</span>
            {{ quotationPreview.notes }}
          </div>
        </div>
        <div class="px-4 py-2 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end gap-2">
          <BaseButton variant="secondary" size="sm" @click="quotationPreview = null">Close</BaseButton>
          <BaseButton variant="primary" size="sm" data-testid="print-quotation-now" @click="printInvoice">
            <i class="ri-printer-line mr-2" />
            Print
          </BaseButton>
        </div>
      </div>
    </div>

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
                {{ editingQuotation ? `Edit Quotation ${editingQuotation.quotation_number}` : 'Create Sales Quotation' }}
              </h3>
              <p class="text-xs text-neutral-400 mt-0.5">
                {{ editingQuotation ? 'Customer and branch stay as issued' : 'Author formal price estimate and terms for commercial client' }}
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
            <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>
            <!-- Customer Selector -->
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                Client / Customer Account *
              </label>
              <select
                v-model="quoteForm.customer_id"
                required
                :disabled="!!editingQuotation"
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
                  :disabled="!!editingQuotation"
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

            <!-- Currency & FX Rate -->
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">Currency</label>
                <select
                  v-model="quoteForm.currency_code"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
                >
                  <option v-for="c in currencyOptions" :key="c" :value="c">{{ c }}</option>
                </select>
              </div>
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1">Exchange Rate (to Base)</label>
                <input
                  v-model.number="quoteForm.exchange_rate"
                  type="number"
                  step="0.000001"
                  min="0.000001"
                  class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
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

              <SalesLineEditor
                v-for="(it, idx) in quoteForm.items"
                :key="idx"
                :line="it"
                :options="productChoices"
                :can-remove="quoteForm.items.length > 1"
                @select="(id: string) => selectProduct(it, id)"
                @search="searchProducts"
                @remove="removeQuoteItem(idx)"
              />

              <!-- Summary calculation -->
              <div class="pt-2 border-t border-neutral-200 dark:border-neutral-800 text-xs space-y-1">
                <div class="flex justify-between text-neutral-500">
                  <span>Subtotal:</span>
                  <span class="font-mono">{{ money(quoteSubtotal, quoteForm.currency_code) }}</span>
                </div>
                <div v-if="quoteDiscountTotal > 0" class="flex justify-between text-neutral-500">
                  <span>Discount:</span>
                  <span class="font-mono">-{{ money(quoteDiscountTotal, quoteForm.currency_code) }}</span>
                </div>
                <div class="flex justify-between text-neutral-500">
                  <span>Tax:</span>
                  <span class="font-mono">{{ money(quoteTaxTotal, quoteForm.currency_code) }}</span>
                </div>
                <div class="flex justify-between font-semibold text-sm pt-1 border-t border-neutral-200 dark:border-neutral-800">
                  <span>Grand Total:</span>
                  <span class="font-mono text-primary">{{ money(quoteGrandTotal, quoteForm.currency_code) }}</span>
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
            {{ editingQuotation ? 'Save Changes' : 'Create Quotation' }}
          </BaseButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import DocumentBrand from '~/components/common/DocumentBrand.vue'
import { useBrandingStore } from '~/stores/branding'
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'
import SalesLineEditor from '~/components/sales/SalesLineEditor.vue'
import AllocatePaymentDrawer from '~/components/sales/AllocatePaymentDrawer.vue'
import CreditNoteDrawer from '~/components/sales/CreditNoteDrawer.vue'
import CreditNotesLedger from '~/components/sales/CreditNotesLedger.vue'
import DeliveryChallansTab from '~/components/sales/DeliveryChallansTab.vue'
import { sumCents, fromCents } from '~/utils/money'
import {
  applyVariant, blankLine, lineAmounts, lineFromSaved, variantLabel,
  type CatalogProduct, type SalesLine, type SavedInvoiceLine,
} from '~/utils/salesLines'

const withCurrency = useBrandingStore().withCurrency

interface InvoiceItem extends SavedInvoiceLine {
  id: string
  line_total: string
}

interface InvoicePayment {
  id: string
  payment_number: string
  payment_date: string
  amount: string
  payment_method: string
  reference_code: string
}

interface Invoice {
  id: string
  invoice_number: string
  customer_id?: string
  notes?: string
  customer_name: string
  customer_tax_id?: string
  payment_terms_days: number
  due_date: string
  subtotal_amount: string
  tax_amount: string
  total_amount: string
  paid_amount: string
  balance_due: string
  currency_code?: string
  exchange_rate?: string
  status: string
  created_at: string
  items: InvoiceItem[]
  payments: InvoicePayment[]
}

interface Quotation {
  id: string
  quotation_number: string
  customer_name: string
  valid_until: string
  total_amount: string
  status: string
}

interface ProformaInvoice {
  currency_code?: string
  id: string
  proforma_number: string
  quotation_id?: string
  quotation_number?: string
  customer_id: string
  customer_name?: string
  total_amount: string
  advance_paid_amount: string
  balance_due: string
  status: string
  created_at: string
}

interface QuotationDetail {
  id: string
  quotation_number: string
  customer_id: string
  customer_name: string
  branch_id: string
  branch_name?: string
  valid_until: string
  subtotal_amount: number
  discount_amount: number
  tax_amount: number
  total_amount: number
  status: string
  notes?: string | null
  items: {
    id: string
    variant_id: string
    sku: string
    variant_name: string
    uom_id: string
    uom_code: string
    uom_conversion_factor: number
    quantity: number
    unit_price: number
    discount_amount: number
    tax_amount: number
    line_total: number
  }[]
}

const api = useApi()
const toast = useToast()

const pageError = ref('')
const formError = ref('')
const detailError = ref('')
const isLoadingDetail = ref(false)
const voidTarget = ref<Invoice | null>(null)
const isVoiding = ref(false)
const props = defineProps<{ section: 'invoices' | 'quotations' | 'proformas' }>()
const isInvoices = props.section === 'invoices'
const isQuotations = props.section === 'quotations'
const isProformas = props.section === 'proformas'
const heading = {
  invoices: { title: 'Invoices', subtitle: 'Tax invoices, payments, delivery challans and credit notes' },
  quotations: { title: 'Quotations', subtitle: 'Price estimates sent to customers' },
  proformas: { title: 'Proforma Invoices', subtitle: 'Advance payments and finalization into tax invoices' },
}[props.section]
const activeTab = ref(isInvoices ? 'all' : props.section)
const searchQuery = ref('')
const invoices = ref<Invoice[]>([])
const quotations = ref<Quotation[]>([])
const proformas = ref<ProformaInvoice[]>([])

const showPaymentModal = ref(false)
const showProformaAdvanceModal = ref(false)
const selectedProforma = ref<ProformaInvoice | null>(null)
const proformaAdvanceAmount = ref<number | undefined>(undefined)
const proformaAdvanceMethod = ref('bank_transfer')
const isSubmittingProformaAdvance = ref(false)
const showPdfModal = ref(false)
const showCreditNoteModal = ref(false)
const showQuotationDrawer = ref(false)
const showInvoiceDrawer = ref(false)

const isLoadingInvoices = ref(false)
const isSubmittingInvoice = ref(false)
const editingInvoice = ref<Invoice | null>(null)
const editingQuotation = ref<Quotation | null>(null)
const quotationPreview = ref<QuotationDetail | null>(null)
const showAllocateDrawer = ref(false)
const isSubmittingPayment = ref(false)
const creditNoteRefresh = ref(0)
const savingQuote = ref(false)

const selectedInvoice = ref<Invoice | null>(null)
const customerList = ref<any[]>([])
const branchList = ref<any[]>([])
const catalogProducts = ref<CatalogProduct[]>([])
const uomIds = ref<Record<string, string>>({})

const invoiceForm = reactive({
  customer_id: '',
  branch_id: '',
  payment_terms_days: 30,
  currency_code: '',
  exchange_rate: 1,
  notes: '',
  items: [blankLine()],
})

const quoteForm = reactive({
  customer_id: '',
  branch_id: '',
  valid_until: new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10),
  currency_code: '',
  exchange_rate: 1,
  notes: '',
  items: [blankLine()],
})


// Form inputs
const paymentAmount = ref<number | undefined>(undefined)
const paymentMethod = ref('bank_transfer')
const paymentRefCode = ref('')
const paymentExchangeRate = ref<number>(1)

const estimatedPaymentFxDiff = computed(() => {
  if (!selectedInvoice.value || !paymentAmount.value) return 0
  const docRate = Number(selectedInvoice.value.exchange_rate || 1)
  const setRate = Number(paymentExchangeRate.value || docRate)
  return Math.round(paymentAmount.value * (setRate - docRate) * 100) / 100
})

const tabs = isInvoices
  ? [
      { id: 'all', label: 'All Invoices' },
      { id: 'unpaid', label: 'Unpaid / Partially Paid' },
      { id: 'paid', label: 'Settled (Paid)' },
      { id: 'challans', label: 'Delivery Challans' },
      { id: 'credit_notes', label: 'Credit Notes' },
    ]
  : []

// KPI Calculations
const totalInvoicedAmount = computed(() => {
  return invoices.value
    .filter(inv => inv.status !== 'cancelled')
    .reduce((acc, inv) => acc + parseFloat(inv.total_amount) * Number(inv.exchange_rate || 1), 0)
})

const totalOutstandingBalance = computed(() => {
  return invoices.value.reduce((acc, inv) => acc + parseFloat(inv.balance_due) * Number(inv.exchange_rate || 1), 0)
})

const totalCollectedAmount = computed(() => {
  return invoices.value.reduce((acc, inv) => acc + parseFloat(inv.paid_amount) * Number(inv.exchange_rate || 1), 0)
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

const filteredProformas = computed(() => {
  return proformas.value.filter((p) => {
    const query = searchQuery.value.toLowerCase().trim()
    return (
      !query ||
      p.proforma_number.toLowerCase().includes(query) ||
      (p.customer_name || '').toLowerCase().includes(query) ||
      (p.quotation_number || '').toLowerCase().includes(query)
    )
  })
})

const openProformaCount = computed(() => proformas.value.filter(p => p.status !== 'finalized').length)

const selectedInvoiceCustomerStoreCredit = computed(() => {
  if (!selectedInvoice.value?.customer_id) return 0
  return Number(customerList.value.find(c => c.id === selectedInvoice.value?.customer_id)?.store_credit_balance || 0)
})

const branding = useBrandingStore()
const money = branding.formatMoney

function statusBadgeVariant(status: string): 'success' | 'warning' | 'primary' | 'neutral' {
  if (status === 'fully_paid' || status === 'finalized') return 'success'
  if (status === 'partially_paid') return 'warning'
  return status === 'issued' ? 'primary' : 'neutral'
}
const currencyOptions = computed(() => [
  ...new Set([branding.data.currency_code, 'USD', 'EUR', 'GBP', 'INR', 'AED', 'CAD', 'AUD', 'SGD', 'JPY'].filter(Boolean)),
])
// New documents start in the organization's currency, which arrives after the forms are built.
watch(() => branding.data.currency_code, (code) => {
  if (!editingInvoice.value) invoiceForm.currency_code = code
  if (!editingQuotation.value) quoteForm.currency_code = code
}, { immediate: true })

function formatDate(dateStr: string) {
  return branding.formatDate(dateStr)
}

// Invoice Creation Form Calculations & Actions
const calculatedDueDate = computed(() => {
  const days = Number(invoiceForm.payment_terms_days) || 0
  return new Date(Date.now() + days * 86400000).toISOString().slice(0, 10)
})

const grossOf = (lines: SalesLine[]) => fromCents(sumCents(lines.map(l => (l.quantity || 0) * (l.unit_price || 0))))
const discountOf = (lines: SalesLine[]) => fromCents(sumCents(lines.map(l => l.discount_amount || 0)))
const taxOf = (lines: SalesLine[]) => fromCents(sumCents(lines.map(l => lineAmounts(l).tax)))
const totalOf = (lines: SalesLine[]) => fromCents(sumCents(lines.map(l => lineAmounts(l).total)))

const invoiceSubtotal = computed(() => grossOf(invoiceForm.items))
const invoiceDiscountTotal = computed(() => discountOf(invoiceForm.items))
const invoiceTaxTotal = computed(() => taxOf(invoiceForm.items))
const invoiceGrandTotal = computed(() => totalOf(invoiceForm.items))

// Product picker: every product seen so far, so a chosen one keeps its label after a new search.
const productChoices = computed(() => {
  const choices = catalogProducts.value.flatMap(p =>
    p.variants.filter(v => !v.inactive).map(v => ({ value: v.id, label: variantLabel(p, v), sublabel: v.sku })),
  )
  // Lines of an invoice being edited keep their label even if the product is not in the loaded list.
  const known = new Set(choices.map(c => c.value))
  for (const line of invoiceForm.items) {
    if (line.variant_id && !known.has(line.variant_id)) {
      known.add(line.variant_id)
      choices.push({ value: line.variant_id, label: line.product_name || line.sku, sublabel: line.sku })
    }
  }
  return choices
})

function mergeProducts(found: CatalogProduct[]) {
  const byId = new Map(catalogProducts.value.map(p => [p.id, p]))
  for (const p of found) byId.set(p.id, p)
  catalogProducts.value = [...byId.values()]
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
// The first load is capped at 100 products, so typing also asks the server.
function searchProducts(query: string) {
  clearTimeout(searchTimer)
  if (!query.trim()) return
  searchTimer = setTimeout(async () => {
    const res = await api.get<CatalogProduct[]>(`/catalog/products?status=active&q=${encodeURIComponent(query.trim())}`)
    if (res.success && res.data) mergeProducts(res.data)
    else formError.value = res.error?.message || 'Could not search products'
  }, 300)
}

function selectProduct(line: SalesLine, variantId: string) {
  for (const product of catalogProducts.value) {
    const variant = product.variants.find(v => v.id === variantId)
    if (variant) {
      applyVariant(line, product, variant, uomIds.value)
      formError.value = ''
      return
    }
  }
}

function addInvoiceItem() {
  invoiceForm.items.push(blankLine())
}

function removeInvoiceItem(idx: number) {
  invoiceForm.items.splice(idx, 1)
}

function resetInvoiceForm() {
  editingInvoice.value = null
  invoiceForm.customer_id = customerList.value[0]?.id || ''
  invoiceForm.branch_id = branchList.value[0]?.id || ''
  invoiceForm.payment_terms_days = 30
  invoiceForm.currency_code = branding.data.currency_code
  invoiceForm.exchange_rate = 1
  invoiceForm.notes = ''
  invoiceForm.items = [blankLine()]
}

function openCreateInvoiceDrawer() {
  if (editingInvoice.value) resetInvoiceForm() // a form left over from an edit must not become a new invoice
  if (!invoiceForm.customer_id && customerList.value.length > 0) {
    invoiceForm.customer_id = customerList.value[0].id
  }
  if (!invoiceForm.branch_id && branchList.value.length > 0) {
    invoiceForm.branch_id = branchList.value[0].id
  }
  formError.value = ''
  showInvoiceDrawer.value = true
}

async function openEditInvoiceDrawer(inv: Invoice) {
  pageError.value = ''
  const res = await api.get<Invoice>(`/billing/invoices/${inv.id}`)
  if (!res.success || !res.data) {
    pageError.value = res.error?.message || 'Could not load the invoice to edit'
    return
  }
  editingInvoice.value = inv
  invoiceForm.customer_id = inv.customer_id || ''
  invoiceForm.payment_terms_days = inv.payment_terms_days
  invoiceForm.currency_code = res.data.currency_code || 'USD'
  invoiceForm.exchange_rate = Number(res.data.exchange_rate || 1)
  invoiceForm.notes = inv.notes || ''
  invoiceForm.items = res.data.items.length > 0 ? res.data.items.map(lineFromSaved) : [blankLine()]
  formError.value = ''
  showInvoiceDrawer.value = true
}

async function submitCreateInvoice() {
  if (invoiceForm.items.length === 0) return
  if (invoiceForm.items.some(it => !it.variant_id)) {
    formError.value = 'Choose a product on every line'
    return
  }
  isSubmittingInvoice.value = true
  formError.value = ''

  try {
    const selectedCust = customerList.value.find(c => c.id === invoiceForm.customer_id)
    const payload = {
      customer_id: invoiceForm.customer_id || (customerList.value[0]?.id ?? undefined),
      customer_name: selectedCust?.name || 'Commercial Customer',
      customer_tax_id: selectedCust?.tax_id || undefined,
      branch_id: invoiceForm.branch_id || (branchList.value[0]?.id ?? undefined),
      payment_terms_days: Number(invoiceForm.payment_terms_days || 30),
      currency_code: invoiceForm.currency_code || undefined,
      exchange_rate: Number(invoiceForm.exchange_rate || 1),
      notes: invoiceForm.notes,
      items: invoiceForm.items.map(it => ({
        variant_id: it.variant_id,
        sku: it.sku,
        product_name: it.product_name,
        uom_id: it.uom_id || undefined,
        uom_code: it.uom_code,
        uom_conversion_factor: it.uom_conversion_factor,
        quantity: it.quantity,
        unit_price: it.unit_price,
        discount_amount: it.discount_amount || 0,
        tax_rate_percent: it.tax_rate_percent,
      })),
    }

    const editing = editingInvoice.value
    const res = editing
      ? await api.put<{ invoice_number: string }>(`/billing/invoices/${editing.id}`, payload)
      : await api.post<{ invoice_number: string }>('/billing/invoices', payload)
    if (!res.success || !res.data) {
      formError.value = res.error?.message || 'The invoice was not saved'
      return
    }

    showInvoiceDrawer.value = false
    activeTab.value = 'all'
    resetInvoiceForm()
    toast.success(`Invoice ${res.data.invoice_number} ${editing ? 'updated' : 'issued'}`)
    await fetchLiveInvoices()
  } finally {
    isSubmittingInvoice.value = false
  }
}

// Modal Handlers
function openPaymentModal(inv: Invoice) {
  selectedInvoice.value = inv
  paymentAmount.value = parseFloat(inv.balance_due)
  paymentExchangeRate.value = Number(inv.exchange_rate || 1)
  paymentRefCode.value = ''
  formError.value = ''
  showPaymentModal.value = true
}

async function submitPayment() {
  if (!selectedInvoice.value || !paymentAmount.value) return
  isSubmittingPayment.value = true
  formError.value = ''

  const res = await api.post(`/billing/invoices/${selectedInvoice.value.id}/payments`, {
    amount: paymentAmount.value,
    payment_method: paymentMethod.value,
    reference_code: paymentRefCode.value || undefined,
    exchange_rate: paymentExchangeRate.value || undefined,
  })
  isSubmittingPayment.value = false
  if (!res.success) {
    formError.value = res.error?.message || 'The payment was not recorded'
    return
  }
  showPaymentModal.value = false
  toast.success(`Payment recorded on ${selectedInvoice.value.invoice_number}`)
  await Promise.all([fetchLiveInvoices(), loadDependencies()])
}

/** What credit notes took off the balance: the part of the total neither paid nor still due. */
function creditApplied(inv: Invoice): number {
  if (inv.status === 'cancelled') return 0
  const cents = Math.round(parseFloat(inv.total_amount) * 100)
    - Math.round(parseFloat(inv.paid_amount) * 100)
    - Math.round(parseFloat(inv.balance_due) * 100)
  return cents / 100
}

// The list carries no lines or payments, so the preview loads the invoice itself.
async function openPdfModal(inv: Invoice) {
  selectedInvoice.value = { ...inv, items: [], payments: [] }
  detailError.value = ''
  isLoadingDetail.value = true
  showPdfModal.value = true

  const res = await api.get<Invoice>(`/billing/invoices/${inv.id}`)
  // Ignore a late answer for an invoice that is no longer the one on screen.
  if (selectedInvoice.value?.id !== inv.id) return
  isLoadingDetail.value = false
  if (!res.success || !res.data) {
    detailError.value = res.error?.message || 'Could not load the invoice details'
    return
  }
  selectedInvoice.value = { ...inv, items: res.data.items ?? [], payments: res.data.payments ?? [] }
}

async function voidInvoice() {
  const inv = voidTarget.value
  if (!inv) return
  isVoiding.value = true
  pageError.value = ''

  const res = await api.post(`/billing/invoices/${inv.id}/cancel`, {})
  isVoiding.value = false
  voidTarget.value = null
  if (res.success) {
    toast.success(`Invoice ${inv.invoice_number} voided`)
  } else {
    pageError.value = res.error?.message || 'The invoice was not voided'
  }
  await fetchLiveInvoices()
}

function printInvoice() {
  if (typeof window !== 'undefined') {
    window.print()
  }
}

function openCreditNoteModal(inv: Invoice) {
  selectedInvoice.value = inv
  showCreditNoteModal.value = true
}

async function onCreditNoteSaved() {
  creditNoteRefresh.value += 1
  await fetchLiveInvoices()
}

const quoteSubtotal = computed(() => grossOf(quoteForm.items))
const quoteDiscountTotal = computed(() => discountOf(quoteForm.items))
const quoteTaxTotal = computed(() => taxOf(quoteForm.items))
const quoteGrandTotal = computed(() => totalOf(quoteForm.items))

function addQuoteItem() {
  quoteForm.items.push(blankLine())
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
    const uoms = await api.get<{ id: string; code: string }[]>('/catalog/uoms')
    if (uoms.success && uoms.data) {
      uomIds.value = Object.fromEntries(uoms.data.map(u => [u.code, u.id]))
    }
    const prods = await api.get<CatalogProduct[]>('/catalog/products?status=active')
    if (prods.success && prods.data) {
      mergeProducts(prods.data)
    } else {
      pageError.value = prods.error?.message || 'Could not load products'
    }
  } catch (e) {
    console.error('Failed to load customers, branches or catalog products', e)
  }
}

async function fetchLiveInvoices() {
  isLoadingInvoices.value = true
  try {
    const res = await api.get<any[]>('/billing/invoices')
    if (res?.success && Array.isArray(res.data)) {
      invoices.value = res.data.map((inv: any) => ({
        id: inv.id,
        invoice_number: inv.invoice_number,
        customer_id: inv.customer_id,
        notes: inv.notes,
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
        items: [],
        payments: [],
      }))
    } else {
      pageError.value = res.error?.message || 'Could not load invoices'
    }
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

function resetQuoteForm() {
  editingQuotation.value = null
  quoteForm.customer_id = customerList.value[0]?.id || ''
  quoteForm.branch_id = branchList.value[0]?.id || ''
  quoteForm.valid_until = new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10)
  quoteForm.currency_code = branding.data.currency_code
  quoteForm.exchange_rate = 1
  quoteForm.notes = ''
  quoteForm.items = [blankLine()]
}

async function openEditQuotationDrawer(q: Quotation) {
  pageError.value = ''
  const res = await api.get<QuotationDetail>(`/crm/quotations/${q.id}`)
  if (!res.success || !res.data) {
    pageError.value = res.error?.message || 'Could not load the quotation to edit'
    return
  }
  editingQuotation.value = q
  quoteForm.customer_id = res.data.customer_id
  quoteForm.branch_id = res.data.branch_id
  quoteForm.valid_until = (res.data.valid_until || '').slice(0, 10)
  quoteForm.currency_code = (res.data as any).currency_code || 'USD'
  quoteForm.exchange_rate = Number((res.data as any).exchange_rate || 1)
  quoteForm.notes = res.data.notes || ''
  quoteForm.items = (res.data.items || []).length > 0
    ? res.data.items.map(it => lineFromSaved({
      variant_id: it.variant_id,
      sku: it.sku,
      product_name: it.variant_name,
      uom_id: it.uom_id,
      uom_code: it.uom_code,
      uom_conversion_factor: String(it.uom_conversion_factor),
      quantity: String(it.quantity),
      unit_price: String(it.unit_price),
      discount_amount: String(it.discount_amount),
      tax_amount: String(it.tax_amount),
    }))
    : [blankLine()]
  formError.value = ''
  activeTab.value = 'quotations'
  showQuotationDrawer.value = true
}

async function openQuotationPreview(q: Quotation) {
  pageError.value = ''
  const res = await api.get<QuotationDetail>(`/crm/quotations/${q.id}`)
  if (!res.success || !res.data) {
    pageError.value = res.error?.message || 'Could not load the quotation'
    return
  }
  quotationPreview.value = { ...res.data, items: res.data.items || [] }
}

async function submitCreateQuotation() {
  formError.value = ''
  if (!quoteForm.customer_id || !quoteForm.branch_id) {
    formError.value = 'Choose a customer and a branch'
    return
  }
  if (quoteForm.items.some(it => !it.variant_id || !it.uom_id)) {
    formError.value = 'Choose a product on every line'
    return
  }
  const editing = editingQuotation.value
  const body = {
    customer_id: quoteForm.customer_id,
    branch_id: quoteForm.branch_id,
    valid_until: quoteForm.valid_until,
    currency_code: quoteForm.currency_code || undefined,
    exchange_rate: Number(quoteForm.exchange_rate || 1),
    notes: quoteForm.notes,
    discount_amount: quoteDiscountTotal.value,
    tax_amount: quoteTaxTotal.value,
    items: quoteForm.items.map(it => ({
      variant_id: it.variant_id,
      uom_id: it.uom_id,
      uom_conversion_factor: it.uom_conversion_factor,
      quantity: it.quantity,
      unit_price: it.unit_price,
      discount_amount: it.discount_amount || 0,
      tax_amount: lineAmounts(it).tax,
    })),
  }
  savingQuote.value = true
  const res = editing
    ? await api.put<{ message: string }>(`/crm/quotations/${editing.id}`, body)
    : await api.post<{ quotation_number: string }>('/crm/quotations', body)
  savingQuote.value = false
  if (!res.success || !res.data) {
    formError.value = res.error?.message || 'The quotation was not saved'
    return
  }
  showQuotationDrawer.value = false
  activeTab.value = 'quotations'
  resetQuoteForm()
  toast.success(editing
    ? `Quotation ${editing.quotation_number} updated`
    : `Quotation ${(res.data as { quotation_number: string }).quotation_number} saved`)
  await fetchLiveQuotations()
}

async function updateQuoteStatus(quoteId: string, status: string) {
  pageError.value = ''
  const res = await api.patch(`/crm/quotations/${quoteId}/status`, { status })
  if (!res.success) {
    pageError.value = res.error?.message || 'The status was not changed'
    return
  }
  const q = quotations.value.find(item => item.id === quoteId)
  if (q) q.status = status
}

function canConvertQuote(status: string) {
  return status === 'draft' || status === 'sent' || status === 'accepted'
}

async function convertQuoteToProforma(quoteId: string) {
  pageError.value = ''
  const res = await api.post(`/crm/quotations/${quoteId}/convert-proforma`, {})
  if (!res.success) {
    pageError.value = res.error?.message || 'The quotation was not converted'
    return
  }
  const q = quotations.value.find(item => item.id === quoteId)
  if (q) q.status = 'converted'
  toast.success('Quotation converted to Proforma Invoice')
  await navigateTo('/proformas')
}

async function fetchLiveProformas() {
  try {
    const res = await api.get<ProformaInvoice[]>('/crm/proforma')
    if (res?.success && Array.isArray(res.data)) {
      proformas.value = res.data.map(p => ({
        ...p,
        total_amount: String(p.total_amount),
        advance_paid_amount: String(p.advance_paid_amount),
        balance_due: String(p.balance_due),
      }))
    }
  } catch (e) {
    console.error('Failed to fetch proforma invoices', e)
  }
}

function openProformaAdvanceModal(p: ProformaInvoice) {
  selectedProforma.value = p
  proformaAdvanceAmount.value = parseFloat(p.balance_due)
  proformaAdvanceMethod.value = 'bank_transfer'
  formError.value = ''
  showProformaAdvanceModal.value = true
}

async function submitProformaAdvance() {
  if (!selectedProforma.value || !proformaAdvanceAmount.value) return
  isSubmittingProformaAdvance.value = true
  formError.value = ''

  const res = await api.post(`/crm/proforma/${selectedProforma.value.id}/advance-payment`, {
    amount: proformaAdvanceAmount.value,
    payment_method: proformaAdvanceMethod.value,
  })
  isSubmittingProformaAdvance.value = false
  if (!res.success) {
    formError.value = res.error?.message || 'Failed to record advance payment'
    return
  }
  showProformaAdvanceModal.value = false
  toast.success(`Advance payment recorded on ${selectedProforma.value.proforma_number}`)
  await fetchLiveProformas()
}

async function finalizeProforma(p: ProformaInvoice) {
  pageError.value = ''
  const res = await api.post<{ invoice_number?: string }>(`/crm/proforma/${p.id}/finalize`, {})
  if (!res.success) {
    pageError.value = res.error?.message || 'Failed to finalize proforma invoice'
    return
  }
  toast.success(`Finalized ${p.proforma_number} into Tax Invoice ${res.data?.invoice_number || ''}`)
  await navigateTo('/sales')
}

async function convertQuoteToInvoice(quoteId: string) {
  const quote = quotations.value.find((q) => q.id === quoteId)
  if (!quote) return
  pageError.value = ''

  // No fallback to the CRM conversion: it would skip the stock check and the ledger.
  const res = await api.post(`/billing/quotations/${quoteId}/convert`, {})
  if (!res.success) {
    pageError.value = res.error?.message || 'The quotation was not converted'
    return
  }
  quote.status = 'converted'
  await navigateTo('/sales')
}

function openCreateQuotationModal() {
  if (editingQuotation.value) resetQuoteForm() // a form left over from an edit must not become a new quotation
  activeTab.value = 'quotations'
  formError.value = ''
  showQuotationDrawer.value = true
  loadDependencies()
}

onMounted(() => {
  branding.load()
  loadDependencies()
  fetchLiveInvoices()
  fetchLiveQuotations()
  fetchLiveProformas()
  const route = useRoute()
  if (route.query.action === 'new') {
    openCreateInvoiceDrawer()
  }
})
</script>
