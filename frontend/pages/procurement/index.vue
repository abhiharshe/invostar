<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <BasePageHeader
      title="Vendor Procurement & Landed Cost"
      subtitle="Purchase Orders, Physical GRN Intake, Freight & Customs Allocations, and 3-Way Matching Bills"
      icon="ri-truck-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="openReceiveGrnModal"
          >
            <i class="ri-inbox-archive-line mr-2" />
            Receive GRN
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            @click="openCreatePoModal"
          >
            <i class="ri-add-line mr-2" />
            Create Purchase Order
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Procurement KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Active Purchase Orders</span>
          <i class="ri-file-paper-2-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ purchaseOrders.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Open supplier agreements</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Pending GRN Intake</span>
          <i class="ri-truck-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-amber-600 dark:text-amber-400">
          {{ pendingGrnCount }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Shipments in transit to DC</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Accounts Payable (AP)</span>
          <i class="ri-money-dollar-circle-line text-lg text-rose-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-rose-600 dark:text-rose-400">
          ${{ totalApBalance.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Unsettled vendor bills</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Landed Cost Allocated</span>
          <i class="ri-ship-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          ${{ totalLandedCostAllocated.toLocaleString(undefined, { minimumFractionDigits: 2 }) }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Freight & customs in asset base</span>
      </BaseCard>
    </div>

    <!-- Filter Tabs & Controls -->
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

        <!-- Search Bar -->
        <div class="relative w-full sm:w-72">
          <i class="ri-search-line absolute left-4 top-1/2 -translate-y-1/2 text-neutral-400 text-sm" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Search vendor or document #..."
            class="w-full pl-8 pr-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 focus:outline-hidden focus:border-primary"
          />
        </div>
      </div>

      <!-- Main Data Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-neutral-200 dark:border-neutral-800 text-xs font-semibold text-neutral-500 uppercase tracking-wider">
              <th class="py-2 px-4">Document #</th>
              <th class="py-2 px-4">Supplier / Vendor</th>
              <th class="py-2 px-4">{{ activeTab === 'grn' ? 'Received Date' : 'Expected Date' }}</th>
              <th class="py-2 px-4 text-right">Order Total</th>
              <th v-if="activeTab === 'bills'" class="py-2 px-4 text-right">Balance Due</th>
              <th v-if="activeTab === 'bills'" class="py-2 px-4 text-center">3-Way Match</th>
              <th class="py-2 px-4 text-center">Status</th>
              <th class="py-2 px-4 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800 text-xs">
            <!-- Purchase Orders View -->
            <template v-if="activeTab === 'po'">
              <tr v-if="filteredPOs.length === 0">
                <td colspan="6" class="py-8 text-center text-neutral-400">
                  No purchase orders found. Click "Create Purchase Order" to issue one.
                </td>
              </tr>
              <tr
                v-for="po in filteredPOs"
                :key="po.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ po.po_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ po.vendor_name }}
                </td>
                <td class="py-4 px-4 text-neutral-500">
                  {{ formatDate(po.expected_delivery_date) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(po.total_amount).toFixed(2) }}
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="po.status === 'received' ? 'success' : po.status === 'approved' ? 'primary' : 'neutral'"
                    size="sm"
                  >
                    {{ po.status }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <div class="flex items-center justify-end gap-2">
                    <button
                      v-if="po.status !== 'received'"
                      type="button"
                      class="px-2 py-0 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-colors"
                      title="Receive physical goods with landed cost allocation"
                      @click="openGrnForPo(po)"
                    >
                      Receive GRN
                    </button>
                  </div>
                </td>
              </tr>
            </template>

            <!-- Goods Received Notes View -->
            <template v-else-if="activeTab === 'grn'">
              <tr v-if="filteredGRNs.length === 0">
                <td colspan="6" class="py-8 text-center text-neutral-400">
                  No Goods Received Notes recorded yet.
                </td>
              </tr>
              <tr
                v-for="grn in filteredGRNs"
                :key="grn.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ grn.grn_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ grn.vendor_name }}
                </td>
                <td class="py-4 px-4 text-neutral-500">
                  {{ formatDate(grn.received_at) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium text-neutral-900 dark:text-neutral-100">
                  <div class="flex flex-col items-end">
                    <span>Landed: ${{ (parseFloat(grn.landed_cost_freight) + parseFloat(grn.landed_cost_customs)).toFixed(2) }}</span>
                    <span class="text-2xs text-neutral-400">Freight + Customs</span>
                  </div>
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge variant="success" size="sm">
                    Verified
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <span class="text-xs text-neutral-400 font-mono">DC Central Vault</span>
                </td>
              </tr>
            </template>

            <!-- Vendor Bills View -->
            <template v-else-if="activeTab === 'bills'">
              <tr v-if="filteredBills.length === 0">
                <td colspan="7" class="py-8 text-center text-neutral-400">
                  No vendor bills found.
                </td>
              </tr>
              <tr
                v-for="bill in filteredBills"
                :key="bill.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <td class="py-4 px-4 font-mono font-medium text-primary">
                  {{ bill.bill_number }}
                </td>
                <td class="py-4 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ bill.vendor_name }}
                </td>
                <td class="py-4 px-4 text-neutral-500">
                  {{ formatDate(bill.due_date) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium text-neutral-900 dark:text-neutral-100">
                  ${{ parseFloat(bill.total_amount).toFixed(2) }}
                </td>
                <td class="py-4 px-4 font-mono text-right font-medium">
                  <span :class="parseFloat(bill.balance_due) > 0 ? 'text-rose-600 dark:text-rose-400' : 'text-neutral-400'">
                    ${{ parseFloat(bill.balance_due).toFixed(2) }}
                  </span>
                </td>
                <td class="py-4 px-4 text-center">
                  <button
                    type="button"
                    class="cursor-pointer"
                    @click="openMatchAuditModal(bill)"
                  >
                    <BaseBadge
                      :variant="bill.is_flagged ? 'danger' : 'success'"
                      size="sm"
                    >
                      <i :class="bill.is_flagged ? 'ri-error-warning-line mr-1' : 'ri-check-line mr-1'" />
                      {{ bill.is_flagged ? 'Variance Flagged' : '3-Way Matched' }}
                    </BaseBadge>
                  </button>
                </td>
                <td class="py-4 px-4 text-center">
                  <BaseBadge
                    :variant="bill.status === 'paid' ? 'success' : bill.status === 'partially_paid' ? 'warning' : 'danger'"
                    size="sm"
                  >
                    {{ bill.status.replace('_', ' ') }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-4 text-right">
                  <div class="flex items-center justify-end gap-2">
                    <button
                      v-if="bill.status !== 'paid'"
                      type="button"
                      class="px-2 py-0 rounded-md bg-primary hover:bg-[#5f5462] text-white text-xs font-medium transition-colors"
                      title="Disburse vendor payment"
                      @click="openDisbursementModal(bill)"
                    >
                      Disburse
                    </button>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Modal 1: Receive GRN with Landed Cost Allocation -->
    <div
      v-if="showGrnModal && selectedPO"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-inbox-archive-line text-lg" />
            <span class="text-base font-semibold font-heading">Goods Received Note & Landed Cost</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showGrnModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
            <div class="text-xs text-neutral-500">Purchase Order</div>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 font-mono">
              {{ selectedPO.po_number }} &bull; {{ selectedPO.vendor_name }}
            </div>
            <div class="text-xs text-neutral-500 mt-1">Total Contract Value: ${{ parseFloat(selectedPO.total_amount).toFixed(2) }}</div>
          </div>

          <!-- Landed Costs Allocation Inputs -->
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Ocean / Freight Cost ($)</label>
              <input
                v-model.number="grnFreightCost"
                type="number"
                step="0.01"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              />
            </div>

            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Customs & Duties ($)</label>
              <input
                v-model.number="grnCustomsCost"
                type="number"
                step="0.01"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
              />
            </div>
          </div>

          <!-- Batch & Expiry -->
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Batch / Lot Identifier</label>
              <input
                v-model="grnBatchNumber"
                type="text"
                placeholder="e.g. LOT-2026-B81"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
              />
            </div>
            <div>
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Received Quantity</label>
              <input
                v-model.number="grnReceivedQuantity"
                type="number"
                class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
              />
            </div>
          </div>

          <!-- Final Landed Asset Valuation Preview -->
          <div class="p-4 rounded-lg bg-primary-tint dark:bg-neutral-800/80 border border-primary/20 space-y-1">
            <span class="text-xs font-semibold text-primary dark:text-neutral-200 block mb-1">Calculated Landed Asset Cost:</span>
            <div class="flex justify-between text-xs">
              <span class="text-neutral-500">Allocated Landed Freight/Duties:</span>
              <span class="font-mono font-medium">${{ ((grnFreightCost || 0) + (grnCustomsCost || 0)).toFixed(2) }}</span>
            </div>
            <div class="flex justify-between text-xs">
              <span class="text-neutral-500">Unit Valuation Base (Weighted):</span>
              <span class="font-mono font-medium text-emerald-600 dark:text-emerald-400">
                +${{ (((grnFreightCost || 0) + (grnCustomsCost || 0)) / (grnReceivedQuantity || 1)).toFixed(2) }} / unit
              </span>
            </div>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showGrnModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold shadow-xs transition-colors"
            @click="submitGRN"
          >
            Confirm Goods Intake & Post
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 2: 3-Way Matching Audit Modal -->
    <div
      v-if="showMatchAuditModal && selectedBill"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-shield-check-line text-lg" />
            <span class="text-base font-semibold font-heading">3-Way Match Verification Audit</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showMatchAuditModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <!-- Status Banner -->
          <div
            :class="[
              'p-4 rounded-lg border text-xs flex items-center gap-3',
              selectedBill.is_flagged
                ? 'bg-rose-50 dark:bg-rose-950/40 border-rose-200 dark:border-rose-900 text-rose-800 dark:text-rose-300'
                : 'bg-emerald-50 dark:bg-emerald-950/40 border-emerald-200 dark:border-emerald-900 text-emerald-800 dark:text-emerald-300',
            ]"
          >
            <i :class="selectedBill.is_flagged ? 'ri-error-warning-fill text-xl' : 'ri-checkbox-circle-fill text-xl'" />
            <div>
              <div class="font-semibold">{{ selectedBill.is_flagged ? 'Variance Flagged - Requires Approval' : 'Strict 3-Way Match Verified' }}</div>
              <div class="text-2xs mt-1">
                {{ selectedBill.is_flagged ? selectedBill.variance_notes : 'PO agreed pricing and GRN physical receipt match vendor billing exactly.' }}
              </div>
            </div>
          </div>

          <!-- Comparison Table -->
          <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden text-xs">
            <table class="w-full text-left">
              <thead class="bg-neutral-100 dark:bg-neutral-800">
                <tr>
                  <th class="py-2 px-4">Verification Check</th>
                  <th class="py-2 px-4">Contract / PO</th>
                  <th class="py-2 px-4">GRN Intake</th>
                  <th class="py-2 px-4 text-right">Vendor Bill</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
                <tr>
                  <td class="py-2 px-4 font-sans font-medium">Billed Quantity</td>
                  <td class="py-2 px-4">50 CTN</td>
                  <td class="py-2 px-4">50 CTN</td>
                  <td class="py-2 px-4 text-right">50 CTN</td>
                </tr>
                <tr>
                  <td class="py-2 px-4 font-sans font-medium">Unit Price / Rate</td>
                  <td class="py-2 px-4">$160.00</td>
                  <td class="py-2 px-4">$160.00</td>
                  <td :class="['py-2 px-4 text-right font-semibold', selectedBill.is_flagged ? 'text-rose-600' : 'text-neutral-900 dark:text-neutral-100']">
                    {{ selectedBill.is_flagged ? '$175.00' : '$160.00' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end">
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium transition-colors"
            @click="showMatchAuditModal = false"
          >
            Dismiss
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 3: Vendor Disbursement Modal -->
    <div
      v-if="showDisbursementModal && selectedBill"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-bank-card-line text-lg" />
            <span class="text-base font-semibold font-heading">Vendor Bill Disbursement</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white p-2" @click="showDisbursementModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
            <div class="text-xs text-neutral-500">Bill #</div>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 font-mono">
              {{ selectedBill.bill_number }} &bull; {{ selectedBill.vendor_name }}
            </div>
            <div class="mt-2 flex justify-between text-xs font-mono">
              <span class="text-neutral-500">Balance Due:</span>
              <span class="font-semibold text-rose-600 dark:text-rose-400">
                ${{ parseFloat(selectedBill.balance_due).toFixed(2) }}
              </span>
            </div>
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Disbursement Amount ($)</label>
            <input
              v-model.number="disbursementAmount"
              type="number"
              step="0.01"
              :max="parseFloat(selectedBill.balance_due)"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-sm font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary"
            />
          </div>

          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Instrument</label>
            <select
              v-model="disbursementMethod"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            >
              <option value="bank_transfer">Outgoing Wire Transfer / ACH</option>
              <option value="cheque">Physical Company Cheque</option>
              <option value="corporate_card">Corporate Credit Card</option>
            </select>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showDisbursementModal = false"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="!disbursementAmount || disbursementAmount <= 0"
            class="px-4 py-2 rounded-md bg-primary hover:bg-[#5f5462] text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="submitDisbursement"
          >
            Execute Disbursement
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'

interface PurchaseOrder {
  id: string
  po_number: string
  vendor_name: string
  expected_delivery_date: string
  total_amount: string
  status: string
}

interface GRN {
  id: string
  grn_number: string
  vendor_name: string
  received_at: string
  landed_cost_freight: string
  landed_cost_customs: string
}

interface VendorBill {
  id: string
  bill_number: string
  vendor_name: string
  due_date: string
  total_amount: string
  paid_amount: string
  balance_due: string
  status: string
  is_flagged: boolean
  variance_notes?: string
}

const activeTab = ref('po')
const searchQuery = ref('')

const purchaseOrders = ref<PurchaseOrder[]>([])
const grns = ref<GRN[]>([])
const vendorBills = ref<VendorBill[]>([])

const showGrnModal = ref(false)
const showMatchAuditModal = ref(false)
const showDisbursementModal = ref(false)

const selectedPO = ref<PurchaseOrder | null>(null)
const selectedBill = ref<VendorBill | null>(null)

// GRN Form
const grnFreightCost = ref<number>(500)
const grnCustomsCost = ref<number>(350)
const grnBatchNumber = ref('LOT-2026-X01')
const grnReceivedQuantity = ref<number>(50)

// Disbursement Form
const disbursementAmount = ref<number | undefined>(undefined)
const disbursementMethod = ref('bank_transfer')

const tabs = [
  { id: 'po', label: 'Purchase Orders (PO)' },
  { id: 'grn', label: 'Goods Received (GRN)' },
  { id: 'bills', label: 'Vendor Bills & 3-Way Match' },
]

function loadInitialData() {
  purchaseOrders.value = [
    {
      id: 'b2000000-0000-0000-0000-000000000001',
      po_number: 'PO-2026-0001',
      vendor_name: 'Highland Fabrics & Apparel Mills',
      expected_delivery_date: new Date(Date.now() + 7 * 86400000).toISOString(),
      total_amount: '8800.00',
      status: 'approved',
    },
    {
      id: 'b2000000-0000-0000-0000-000000000002',
      po_number: 'PO-2026-0002',
      vendor_name: 'Artisan Gourmet Supply Co.',
      expected_delivery_date: new Date(Date.now() + 12 * 86400000).toISOString(),
      total_amount: '4200.00',
      status: 'received',
    },
  ]

  grns.value = [
    {
      id: 'grn-1',
      grn_number: 'GRN-2026-0001',
      vendor_name: 'Artisan Gourmet Supply Co.',
      received_at: new Date(Date.now() - 3 * 86400000).toISOString(),
      landed_cost_freight: '400.00',
      landed_cost_customs: '250.00',
    },
  ]

  vendorBills.value = [
    {
      id: 'e2000000-0000-0000-0000-000000000001',
      bill_number: 'BILL-2026-8819',
      vendor_name: 'Highland Fabrics & Apparel Mills',
      due_date: new Date(Date.now() + 28 * 86400000).toISOString(),
      total_amount: '8800.00',
      paid_amount: '4000.00',
      balance_due: '4800.00',
      status: 'partially_paid',
      is_flagged: false,
    },
    {
      id: 'e2000000-0000-0000-0000-000000000002',
      bill_number: 'BILL-2026-9912',
      vendor_name: 'Pacific Freight Logistix',
      due_date: new Date(Date.now() - 5 * 86400000).toISOString(),
      total_amount: '3200.00',
      paid_amount: '0.00',
      balance_due: '3200.00',
      status: 'unpaid',
      is_flagged: true,
      variance_notes: 'Price variance detected: Billed $175.00 exceeds PO cost $160.00 (+9.3%)',
    },
  ]
}

onMounted(() => {
  loadInitialData()
})

const pendingGrnCount = computed(() => {
  return purchaseOrders.value.filter((p) => p.status !== 'received').length
})

const totalApBalance = computed(() => {
  return vendorBills.value.reduce((acc, b) => acc + parseFloat(b.balance_due), 0)
})

const totalLandedCostAllocated = computed(() => {
  return grns.value.reduce(
    (acc, g) => acc + parseFloat(g.landed_cost_freight) + parseFloat(g.landed_cost_customs),
    0
  )
})

// Filters
const filteredPOs = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return purchaseOrders.value.filter(
    (po) => !q || po.po_number.toLowerCase().includes(q) || po.vendor_name.toLowerCase().includes(q)
  )
})

const filteredGRNs = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return grns.value.filter(
    (g) => !q || g.grn_number.toLowerCase().includes(q) || g.vendor_name.toLowerCase().includes(q)
  )
})

const filteredBills = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return vendorBills.value.filter(
    (b) => !q || b.bill_number.toLowerCase().includes(q) || b.vendor_name.toLowerCase().includes(q)
  )
})

function formatDate(dateStr: string) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString([], {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

// Handlers
function openGrnForPo(po: PurchaseOrder) {
  selectedPO.value = po
  showGrnModal.value = true
}

function submitGRN() {
  if (!selectedPO.value) return
  selectedPO.value.status = 'received'

  grns.value.unshift({
    id: `grn-${Date.now()}`,
    grn_number: `GRN-2026-${Math.floor(1000 + Math.random() * 9000)}`,
    vendor_name: selectedPO.value.vendor_name,
    received_at: new Date().toISOString(),
    landed_cost_freight: (grnFreightCost.value || 0).toFixed(2),
    landed_cost_customs: (grnCustomsCost.value || 0).toFixed(2),
  })

  showGrnModal.value = false
  activeTab.value = 'grn'
}

function openMatchAuditModal(bill: VendorBill) {
  selectedBill.value = bill
  showMatchAuditModal.value = true
}

function openDisbursementModal(bill: VendorBill) {
  selectedBill.value = bill
  disbursementAmount.value = parseFloat(bill.balance_due)
  showDisbursementModal.value = true
}

function submitDisbursement() {
  if (!selectedBill.value || !disbursementAmount.value) return
  const bill = selectedBill.value
  const disb = disbursementAmount.value

  const newPaid = parseFloat(bill.paid_amount) + disb
  const newBal = Math.max(0, parseFloat(bill.total_amount) - newPaid)

  bill.paid_amount = newPaid.toFixed(2)
  bill.balance_due = newBal.toFixed(2)
  bill.status = newBal <= 0 ? 'paid' : 'partially_paid'

  showDisbursementModal.value = false
}

function openReceiveGrnModal() {
  if (purchaseOrders.value.length > 0) {
    selectedPO.value = purchaseOrders.value[0]
    showGrnModal.value = true
  }
}

function openCreatePoModal() {
  purchaseOrders.value.unshift({
    id: `po-${Date.now()}`,
    po_number: `PO-2026-${Math.floor(1000 + Math.random() * 9000)}`,
    vendor_name: 'Direct Global Importers Co.',
    expected_delivery_date: new Date(Date.now() + 15 * 86400000).toISOString(),
    total_amount: '6500.00',
    status: 'approved',
  })
}
</script>

