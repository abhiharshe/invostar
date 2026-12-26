<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Promotions & Coupons"
      subtitle="Configure discounts, percentage markdowns, Buy-X-Get-Y offers, and checkout coupon codes"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Promotions & Coupons' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-ticket-line"
          @click="openCreateCouponModal"
        >
          New Coupon Code
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          icon="ri-add-line"
          @click="openCreatePromoModal"
        >
          New Promotion
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Feedback Banner -->
    <div
      v-if="feedbackBanner"
      :class="[
        'p-4 rounded-lg border flex items-center justify-between gap-4 text-xs',
        feedbackBanner.type === 'success'
          ? 'bg-emerald-50 dark:bg-emerald-950/30 border-emerald-200 dark:border-emerald-900/50 text-emerald-700 dark:text-emerald-300'
          : 'bg-rose-50 dark:bg-rose-950/30 border-rose-200 dark:border-rose-900/50 text-rose-700 dark:text-rose-300',
      ]"
    >
      <div class="flex items-center gap-2">
        <i
          :class="[
            feedbackBanner.type === 'success' ? 'ri-checkbox-circle-line' : 'ri-error-warning-line',
            'text-base shrink-0',
          ]"
        />
        <span>{{ feedbackBanner.message }}</span>
      </div>
      <button
        type="button"
        class="p-2 rounded-md hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 transition-colors cursor-pointer"
        @click="feedbackBanner = null"
      >
        <i class="ri-close-line text-sm" />
      </button>
    </div>

    <!-- Summary KPI Cards -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-[#766a7a] dark:text-[#a093a4]">
            <i class="ri-megaphone-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Total Campaigns</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ promotions.length }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 flex items-center justify-center text-emerald-600 dark:text-emerald-400">
            <i class="ri-checkbox-circle-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Active Offers</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ activePromotionsCount }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-indigo-50 dark:bg-indigo-950/30 flex items-center justify-center text-indigo-600 dark:text-indigo-400">
            <i class="ri-coupon-3-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">Claimable Coupons</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ coupons.length }}</div>
          </div>
        </div>
      </BaseCard>

      <BaseCard>
        <div class="flex items-center gap-4">
          <div class="w-10 h-10 rounded-lg bg-amber-50 dark:bg-amber-950/30 flex items-center justify-center text-amber-600 dark:text-amber-400">
            <i class="ri-gift-line text-lg" />
          </div>
          <div>
            <div class="text-xs text-neutral-500 font-medium">BXGY Deals</div>
            <div class="text-lg font-semibold text-neutral-900 dark:text-white mt-0">{{ bxgyCount }}</div>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Navigation Tabs -->
    <div class="flex items-center gap-2 border-b border-neutral-200 dark:border-neutral-800">
      <button
        type="button"
        :class="[
          'px-4 py-2.5 text-xs font-medium border-b-2 transition-colors cursor-pointer flex items-center gap-2',
          activeTab === 'campaigns'
            ? 'border-[#766a7a] text-[#766a7a] dark:text-[#a093a4] dark:border-[#a093a4]'
            : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
        ]"
        @click="activeTab = 'campaigns'"
      >
        <i class="ri-percent-line text-sm" />
        <span>Discount Campaigns ({{ promotions.length }})</span>
      </button>

      <button
        type="button"
        :class="[
          'px-4 py-2.5 text-xs font-medium border-b-2 transition-colors cursor-pointer flex items-center gap-2',
          activeTab === 'coupons'
            ? 'border-[#766a7a] text-[#766a7a] dark:text-[#a093a4] dark:border-[#a093a4]'
            : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
        ]"
        @click="activeTab = 'coupons'"
      >
        <i class="ri-coupon-3-line text-sm" />
        <span>Coupon Codes ({{ coupons.length }})</span>
      </button>
    </div>

    <!-- TAB 1: Campaigns Table -->
    <div v-if="activeTab === 'campaigns'" class="space-y-4">
      <BaseCard :padded="false">
        <!-- Filters Toolbar -->
        <div class="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
          <div class="w-full sm:w-80">
            <BaseInput
              v-model="searchQuery"
              placeholder="Search by promotion name..."
              prefix-icon="ri-search-line"
            />
          </div>

          <div class="flex items-center gap-4 justify-end flex-wrap">
            <div class="w-40">
              <BaseSelect
                v-model="selectedType"
                :options="promoTypeOptions"
                :searchable="false"
                placeholder="All Types"
              />
            </div>
            <div class="w-36">
              <BaseSelect
                v-model="selectedStatus"
                :options="statusOptions"
                :searchable="false"
                placeholder="All Statuses"
              />
            </div>
          </div>
        </div>

        <!-- Table -->
        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-800/50 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider font-medium">
              <tr>
                <th class="px-6 py-3">Campaign & Type</th>
                <th class="px-6 py-3">Rule / Reward</th>
                <th class="px-6 py-3">Priority</th>
                <th class="px-6 py-3">Campaign Window</th>
                <th class="px-6 py-3">Exclusivity</th>
                <th class="px-6 py-3">Status</th>
                <th class="px-6 py-3 text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <!-- Skeleton -->
              <tr v-if="isLoading" v-for="i in 5" :key="`skel-${i}`">
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-40" /></td>
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-28" /></td>
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-12" /></td>
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-32" /></td>
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-16" /></td>
                <td class="px-6 py-4"><BaseSkeleton class="h-4 w-16" /></td>
                <td class="px-6 py-4 text-right"><BaseSkeleton class="h-4 w-16 ml-auto" /></td>
              </tr>

              <!-- Empty State -->
              <tr v-else-if="filteredPromotions.length === 0">
                <td colspan="7" class="px-6 py-12 text-center">
                  <div class="flex flex-col items-center justify-center">
                    <div class="w-12 h-12 rounded-full bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-neutral-400 mb-2">
                      <i class="ri-percent-line text-2xl" />
                    </div>
                    <h3 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">No promotions found</h3>
                    <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 max-w-sm">
                      Create promotional campaigns to drive checkout volume with percentage discounts, instant flat rebates, or Buy-X-Get-Y deals.
                    </p>
                    <BaseButton
                      variant="primary"
                      size="sm"
                      icon="ri-add-line"
                      class="mt-4"
                      @click="openCreatePromoModal"
                    >
                      Add Promotion
                    </BaseButton>
                  </div>
                </td>
              </tr>

              <!-- Data Rows -->
              <tr
                v-else
                v-for="promo in filteredPromotions"
                :key="promo.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/40 transition-colors"
              >
                <td class="px-6 py-4">
                  <div class="flex items-center gap-3">
                    <div class="w-8 h-8 rounded-lg bg-[#766a7a]/10 dark:bg-[#766a7a]/20 flex items-center justify-center text-[#766a7a] dark:text-[#a093a4] shrink-0">
                      <i :class="[getPromoIcon(promo.promotion_type), 'text-base']" />
                    </div>
                    <div>
                      <div class="font-medium text-neutral-900 dark:text-neutral-100">
                        {{ promo.name }}
                      </div>
                      <BaseBadge :variant="getPromoBadgeVariant(promo.promotion_type)" class="mt-1">
                        {{ formatPromoType(promo.promotion_type) }}
                      </BaseBadge>
                    </div>
                  </div>
                </td>

                <td class="px-6 py-4">
                  <div class="text-neutral-700 dark:text-neutral-300 font-medium">
                    {{ formatRuleSummary(promo) }}
                  </div>
                </td>

                <td class="px-6 py-4 font-mono text-[11px] text-neutral-600 dark:text-neutral-400">
                  Tier {{ promo.priority }}
                </td>

                <td class="px-6 py-4 text-neutral-500 text-[11px]">
                  <div>{{ formatDate(promo.start_at) }}</div>
                  <div>to {{ formatDate(promo.end_at) }}</div>
                </td>

                <td class="px-6 py-4">
                  <span
                    v-if="promo.is_exclusive"
                    class="inline-flex items-center gap-1 text-[11px] font-medium text-amber-600 dark:text-amber-400"
                  >
                    <i class="ri-shield-star-line text-xs" />
                    Exclusive
                  </span>
                  <span v-else class="text-[11px] text-neutral-400">
                    Stackable
                  </span>
                </td>

                <td class="px-6 py-4">
                  <BaseBadge :variant="promo.is_active ? 'success' : 'neutral'">
                    {{ promo.is_active ? 'Active' : 'Inactive' }}
                  </BaseBadge>
                </td>

                <td class="px-6 py-4 text-right">
                  <div class="flex items-center justify-end gap-1">
                    <button
                      type="button"
                      class="p-1.5 rounded hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                      title="Edit Campaign"
                      @click="editPromotion(promo)"
                    >
                      <i class="ri-edit-line text-sm" />
                    </button>
                    <button
                      type="button"
                      class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 transition-colors"
                      title="Delete Campaign"
                      @click="promptDeletePromotion(promo)"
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
    </div>

    <!-- TAB 2: Coupons Table -->
    <div v-else class="space-y-4">
      <BaseCard :padded="false">
        <div class="p-4 flex items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
          <div>
            <h3 class="text-xs font-semibold uppercase tracking-wider text-neutral-700 dark:text-neutral-300">
              Claimable Promotional Coupons
            </h3>
            <p class="text-[11px] text-neutral-500">
              Cashiers or customers can enter these codes at POS checkout or on invoice receipts
            </p>
          </div>
          <BaseButton
            variant="primary"
            size="sm"
            icon="ri-add-line"
            @click="openCreateCouponModal"
          >
            Create Coupon
          </BaseButton>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-800/50 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider font-medium">
              <tr>
                <th class="px-6 py-3">Coupon Code</th>
                <th class="px-6 py-3">Linked Campaign</th>
                <th class="px-6 py-3">Usage Metrics</th>
                <th class="px-6 py-3">Per Customer Limit</th>
                <th class="px-6 py-3">Status</th>
                <th class="px-6 py-3 text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr v-if="coupons.length === 0">
                <td colspan="6" class="px-6 py-12 text-center text-neutral-500">
                  No coupon codes registered yet. Click 'Create Coupon' to generate codes like WELCOME10 or FLASH20.
                </td>
              </tr>
              <tr
                v-else
                v-for="coupon in coupons"
                :key="coupon.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/40 transition-colors"
              >
                <td class="px-6 py-4">
                  <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded font-mono font-semibold text-xs bg-neutral-100 dark:bg-neutral-800 text-[#766a7a] dark:text-[#a093a4] border border-neutral-200 dark:border-neutral-700">
                    <i class="ri-ticket-2-line text-sm" />
                    {{ coupon.code }}
                  </span>
                </td>

                <td class="px-6 py-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ coupon.promotion_name || 'Standard Campaign' }}
                </td>

                <td class="px-6 py-4">
                  <span class="font-medium text-neutral-700 dark:text-neutral-300">
                    {{ coupon.current_usage_count || 0 }}
                  </span>
                  <span class="text-neutral-400">
                    / {{ coupon.max_total_uses ? `${coupon.max_total_uses} uses` : 'Unlimited' }}
                  </span>
                </td>

                <td class="px-6 py-4 text-neutral-600 dark:text-neutral-400">
                  {{ coupon.max_uses_per_customer || 1 }} per customer
                </td>

                <td class="px-6 py-4">
                  <BaseBadge :variant="coupon.is_active ? 'success' : 'neutral'">
                    {{ coupon.is_active ? 'Active' : 'Inactive' }}
                  </BaseBadge>
                </td>

                <td class="px-6 py-4 text-right">
                  <button
                    type="button"
                    class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 transition-colors"
                    title="Delete Coupon"
                    @click="promptDeleteCoupon(coupon)"
                  >
                    <i class="ri-delete-bin-line text-sm" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </div>

    <!-- Create / Edit Promotion Drawer -->
    <BaseDrawer
      v-model="isPromoModalOpen"
      :title="isEditingPromo ? 'Edit Promotion Campaign' : 'Create Promotion Campaign'"
      :subtitle="isEditingPromo ? 'Modify campaign parameters and discount rules' : 'Set up automatic or coupon-activated promotional rules'"
      size="xl"
      @update:model-value="handlePromoModalClose"
    >
      <form class="space-y-6" @submit.prevent="savePromotion">
        <!-- Error Alert -->
        <div
          v-if="formError"
          class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 flex items-center gap-2 text-xs text-rose-700 dark:text-rose-300"
        >
          <i class="ri-error-warning-line text-base shrink-0" />
          <span>{{ formError }}</span>
        </div>

        <!-- Section 1: Campaign Header -->
        <div class="space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800 pb-2">
            1. Campaign Metadata
          </h4>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="promoForm.name"
              label="Campaign Name"
              placeholder="e.g. Summer Kickoff 15% Off"
              required
            />
            <BaseSelect
              v-model="promoForm.promotion_type"
              label="Promotion Mechanism"
              :options="typeSelectOptions"
              :searchable="false"
              required
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <BaseInput
              v-model="promoForm.start_at"
              type="date"
              label="Start Date"
              required
            />
            <BaseInput
              v-model="promoForm.end_at"
              type="date"
              label="End Date"
              required
            />
            <BaseInput
              v-model="promoForm.priority"
              type="number"
              label="Priority (Higher = Evaluated First)"
              min="1"
              required
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
            <label class="flex items-center gap-3 p-3 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-900/50 cursor-pointer">
              <input
                v-model="promoForm.is_exclusive"
                type="checkbox"
                class="rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a]"
              />
              <div>
                <span class="text-xs font-medium text-neutral-900 dark:text-neutral-100">Exclusive Campaign</span>
                <p class="text-[11px] text-neutral-500">Prevent further stacking of other promotions when this offer applies</p>
              </div>
            </label>

            <label class="flex items-center gap-3 p-3 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50/50 dark:bg-neutral-900/50 cursor-pointer">
              <input
                v-model="promoForm.is_active"
                type="checkbox"
                class="rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a]"
              />
              <div>
                <span class="text-xs font-medium text-neutral-900 dark:text-neutral-100">Active Status</span>
                <p class="text-[11px] text-neutral-500">Enable this campaign immediately during checkouts</p>
              </div>
            </label>
          </div>
        </div>

        <!-- Section 2: Reward & Calculation Rules -->
        <div class="space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800 pb-2">
            2. Reward & Qualification Rules
          </h4>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="promoForm.min_order_subtotal"
              type="number"
              :label="withCurrency('Minimum Order Subtotal')"
              placeholder="0.00"
            />

            <!-- Percentage Fields -->
            <template v-if="promoForm.promotion_type === 'percentage_discount'">
              <BaseInput
                v-model="promoForm.discount_percentage"
                type="number"
                label="Discount Percentage (%)"
                placeholder="e.g. 15"
                required
              />
              <BaseInput
                v-model="promoForm.max_discount_cap"
                type="number"
                :label="withCurrency('Maximum Discount Cap')"
                placeholder="e.g. 25.00"
              />
            </template>

            <!-- Flat Amount Fields -->
            <template v-else-if="promoForm.promotion_type === 'flat_discount'">
              <BaseInput
                v-model="promoForm.discount_flat_amount"
                type="number"
                :label="withCurrency('Flat Discount Amount')"
                placeholder="e.g. 10.00"
                required
              />
            </template>

            <!-- BXGY Fields -->
            <template v-else-if="promoForm.promotion_type === 'bxgy'">
              <BaseInput
                v-model="promoForm.buy_quantity"
                type="number"
                label="Buy Quantity"
                min="1"
                placeholder="e.g. 2"
                required
              />
              <BaseInput
                v-model="promoForm.get_quantity"
                type="number"
                label="Get Quantity"
                min="1"
                placeholder="e.g. 1"
                required
              />
              <BaseInput
                v-model="promoForm.get_discount_percentage"
                type="number"
                label="Get Discount % (100 = Free)"
                placeholder="100"
                required
              />
            </template>
          </div>
        </div>

        <!-- Section 3: Coupon Code Setup (When Creating) -->
        <div v-if="!isEditingPromo" class="space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800 pb-2">
            3. Optional Coupon Activation Code
          </h4>
          <p class="text-[11px] text-neutral-500">
            If left blank, this campaign automatically applies to any cart meeting subtotal criteria. Enter a code if customer entry is required.
          </p>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="promoForm.coupon_code"
              label="Coupon Code (e.g. SUMMER15)"
              placeholder="Leave blank for automatic discount"
            />
            <BaseInput
              v-model="promoForm.max_coupon_uses"
              type="number"
              label="Maximum Total Redemptions"
              placeholder="Leave blank for unlimited"
            />
          </div>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2 w-full">
          <BaseButton variant="outline" size="sm" @click="handlePromoModalClose">
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSaving"
            @click="savePromotion"
          >
            {{ isEditingPromo ? 'Update Campaign' : 'Create Campaign' }}
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Create Coupon Drawer -->
    <BaseDrawer
      v-model="isCouponModalOpen"
      title="Create Coupon Code"
      subtitle="Attach a redeemable promo code to an existing promotional campaign"
      size="md"
      @update:model-value="isCouponModalOpen = false"
    >
      <form class="space-y-4" @submit.prevent="saveCoupon">
        <BaseSelect
          v-model="couponForm.promotion_id"
          label="Target Campaign"
          :options="promoSelectOptions"
          placeholder="Select campaign..."
          required
        />

        <BaseInput
          v-model="couponForm.code"
          label="Coupon Code"
          placeholder="e.g. VIP2026"
          required
        />

        <div class="grid grid-cols-2 gap-4">
          <BaseInput
            v-model="couponForm.max_total_uses"
            type="number"
            label="Total Usage Limit"
            placeholder="Unlimited"
          />
          <BaseInput
            v-model="couponForm.max_uses_per_customer"
            type="number"
            label="Per Customer Limit"
            min="1"
            required
          />
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2 w-full">
          <BaseButton variant="outline" size="sm" @click="isCouponModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="isSaving"
            @click="saveCoupon"
          >
            Generate Coupon
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Confirm Delete Dialog -->
    <BaseConfirmDialog
      v-model="isDeleteModalOpen"
      :title="deleteTargetType === 'promo' ? 'Delete Promotion Campaign' : 'Delete Coupon Code'"
      :message="deleteConfirmMessage"
      confirm-text="Delete"
      confirm-variant="danger"
      :loading="isDeleting"
      @confirm="executeDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseConfirmDialog from '~/components/common/BaseConfirmDialog.vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

definePageMeta({
  layout: 'default',
})

const api = useApi()

const activeTab = ref<'campaigns' | 'coupons'>('campaigns')
const isLoading = ref(true)
const isSaving = ref(false)
const isDeleting = ref(false)

const promotions = ref<any[]>([])
const coupons = ref<any[]>([])

const searchQuery = ref('')
const selectedType = ref<string | number>('')
const selectedStatus = ref<string | number>('all')

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const formError = ref('')

// Form states
const isPromoModalOpen = ref(false)
const isEditingPromo = ref(false)
const editingPromoID = ref('')

const isCouponModalOpen = ref(false)

const promoForm = reactive({
  name: '',
  promotion_type: 'percentage_discount',
  priority: 10,
  is_exclusive: false,
  is_active: true,
  start_at: new Date().toISOString().split('T')[0],
  end_at: new Date(Date.now() + 30 * 24 * 3600 * 1000).toISOString().split('T')[0],
  min_order_subtotal: '0.00',
  discount_percentage: '10.00',
  discount_flat_amount: '5.00',
  max_discount_cap: '',
  buy_quantity: 2,
  get_quantity: 1,
  get_discount_percentage: '100',
  coupon_code: '',
  max_coupon_uses: '',
})

const couponForm = reactive({
  promotion_id: '',
  code: '',
  max_total_uses: '',
  max_uses_per_customer: 1,
})

// Delete State
const isDeleteModalOpen = ref(false)
const deleteTargetType = ref<'promo' | 'coupon'>('promo')
const itemToDelete = ref<any | null>(null)

const deleteConfirmMessage = computed(() => {
  if (deleteTargetType.value === 'promo') {
    return `Are you sure you want to delete campaign '${itemToDelete.value?.name}'? Any associated coupons will also be invalidated.`
  }
  return `Are you sure you want to delete coupon code '${itemToDelete.value?.code}'?`
})

// Options
const promoTypeOptions: SelectOption[] = [
  { label: 'All Types', value: '' },
  { label: 'Percentage (%)', value: 'percentage_discount' },
  { label: 'Flat Discount', value: 'flat_discount' },
  { label: 'Buy X Get Y (BXGY)', value: 'bxgy' },
]

const statusOptions: SelectOption[] = [
  { label: 'All Statuses', value: 'all' },
  { label: 'Active', value: 'active' },
  { label: 'Inactive', value: 'inactive' },
]

const typeSelectOptions: SelectOption[] = [
  { label: 'Percentage Discount (%)', value: 'percentage_discount' },
  { label: 'Flat Amount Savings', value: 'flat_discount' },
  { label: 'Buy X Get Y (BXGY)', value: 'bxgy' },
]

const promoSelectOptions = computed<SelectOption[]>(() => {
  return promotions.value.map((p) => ({
    label: `${p.name} (${formatPromoType(p.promotion_type)})`,
    value: p.id,
  }))
})

// Computed KPI Metrics
const activePromotionsCount = computed(() => {
  return promotions.value.filter((p) => p.is_active).length
})

const bxgyCount = computed(() => {
  return promotions.value.filter((p) => p.promotion_type === 'bxgy').length
})

const filteredPromotions = computed(() => {
  return promotions.value.filter((p) => {
    if (searchQuery.value) {
      const q = searchQuery.value.toLowerCase()
      if (!p.name?.toLowerCase().includes(q)) return false
    }
    if (selectedType.value && p.promotion_type !== selectedType.value) {
      return false
    }
    if (selectedStatus.value === 'active' && !p.is_active) {
      return false
    }
    if (selectedStatus.value === 'inactive' && p.is_active) {
      return false
    }
    return true
  })
})

function formatPromoType(type: string): string {
  switch (type) {
    case 'percentage_discount':
      return 'Percentage'
    case 'flat_discount':
      return 'Flat Amount'
    case 'bxgy':
      return 'Buy X Get Y'
    default:
      return type || 'Discount'
  }
}

function getPromoBadgeVariant(type: string): 'primary' | 'success' | 'warning' | 'neutral' {
  switch (type) {
    case 'percentage_discount':
      return 'primary'
    case 'flat_discount':
      return 'success'
    case 'bxgy':
      return 'warning'
    default:
      return 'neutral'
  }
}

function getPromoIcon(type: string): string {
  switch (type) {
    case 'percentage_discount':
      return 'ri-percent-line'
    case 'flat_discount':
      return 'ri-wallet-3-line'
    case 'bxgy':
      return 'ri-gift-line'
    default:
      return 'ri-coupon-3-line'
  }
}

function formatRuleSummary(promo: any): string {
  const rule = promo.rules?.[0]
  if (!rule) {
    if (promo.promotion_type === 'percentage_discount') return 'Percentage Markdown'
    if (promo.promotion_type === 'flat_discount') return 'Instant Cash Savings'
    if (promo.promotion_type === 'bxgy') return 'Buy X Get Y Deal'
    return 'Promotional Rule'
  }

  if (promo.promotion_type === 'percentage_discount') {
    const pct = rule.discount_percentage || 10
    const min = Number(rule.min_order_subtotal) > 0 ? ` (min ${money(rule.min_order_subtotal)})` : ''
    const cap = rule.max_discount_cap ? `, cap ${money(rule.max_discount_cap)}` : ''
    return `${pct}% off order${min}${cap}`
  }
  if (promo.promotion_type === 'flat_discount') {
    const amt = rule.discount_flat_amount || 5
    const min = Number(rule.min_order_subtotal) > 0 ? ` on orders over ${money(rule.min_order_subtotal)}` : ''
    return `${money(amt)} off${min}`
  }
  if (promo.promotion_type === 'bxgy') {
    const buy = rule.buy_quantity || 2
    const get = rule.get_quantity || 1
    const pct = rule.get_discount_percentage || 100
    return `Buy ${buy} Get ${get} (${pct}% off)`
  }
  return 'Campaign Deal'
}

function formatDate(dateStr: string): string {
  if (!dateStr) return '-'
  try {
    return new Date(dateStr).toLocaleDateString('en-US', {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
    })
  } catch {
    return dateStr
  }
}

async function fetchPromotionsAndCoupons() {
  isLoading.value = true
  try {
    const [promoRes, couponRes] = await Promise.all([
      api.get<any[]>('/api/v1/promotions'),
      api.get<any[]>('/api/v1/promotions/coupons'),
    ])
    promotions.value = promoRes.data || []
    coupons.value = couponRes.data || []
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err.message || 'Failed to load promotional campaigns',
    }
  } finally {
    isLoading.value = false
  }
}

function openCreatePromoModal() {
  isEditingPromo.value = false
  editingPromoID.value = ''
  formError.value = ''
  promoForm.name = ''
  promoForm.promotion_type = 'percentage_discount'
  promoForm.priority = 10
  promoForm.is_exclusive = false
  promoForm.is_active = true
  promoForm.start_at = new Date().toISOString().split('T')[0]
  promoForm.end_at = new Date(Date.now() + 30 * 24 * 3600 * 1000).toISOString().split('T')[0]
  promoForm.min_order_subtotal = '0.00'
  promoForm.discount_percentage = '15.00'
  promoForm.discount_flat_amount = '5.00'
  promoForm.max_discount_cap = ''
  promoForm.buy_quantity = 2
  promoForm.get_quantity = 1
  promoForm.get_discount_percentage = '100'
  promoForm.coupon_code = ''
  promoForm.max_coupon_uses = ''
  isPromoModalOpen.value = true
}

async function editPromotion(promo: any) {
  try {
    const res = await api.get<any>(`/api/v1/promotions/${promo.id}`)
    const data = res.data
    isEditingPromo.value = true
    editingPromoID.value = promo.id
    formError.value = ''

    promoForm.name = data.name
    promoForm.promotion_type = data.promotion_type
    promoForm.priority = data.priority || 10
    promoForm.is_exclusive = data.is_exclusive
    promoForm.is_active = data.is_active
    promoForm.start_at = data.start_at ? data.start_at.split('T')[0] : ''
    promoForm.end_at = data.end_at ? data.end_at.split('T')[0] : ''

    const rule = data.rules?.[0]
    if (rule) {
      promoForm.min_order_subtotal = String(rule.min_order_subtotal || '0.00')
      promoForm.discount_percentage = String(rule.discount_percentage || '10.00')
      promoForm.discount_flat_amount = String(rule.discount_flat_amount || '5.00')
      promoForm.max_discount_cap = rule.max_discount_cap ? String(rule.max_discount_cap) : ''
      promoForm.buy_quantity = rule.buy_quantity || 2
      promoForm.get_quantity = rule.get_quantity || 1
      promoForm.get_discount_percentage = String(rule.get_discount_percentage || '100')
    }

    isPromoModalOpen.value = true
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: 'Failed to load promotion: ' + err.message,
    }
  }
}

function handlePromoModalClose() {
  isPromoModalOpen.value = false
  formError.value = ''
}

async function savePromotion() {
  if (!promoForm.name.trim()) {
    formError.value = 'Campaign name is required'
    return
  }

  isSaving.value = true
  formError.value = ''

  try {
    const payload: any = {
      name: promoForm.name.trim(),
      promotion_type: promoForm.promotion_type,
      priority: Number(promoForm.priority) || 10,
      is_exclusive: promoForm.is_exclusive,
      is_active: promoForm.is_active,
      start_at: new Date(promoForm.start_at).toISOString(),
      end_at: new Date(promoForm.end_at).toISOString(),
      min_order_subtotal: promoForm.min_order_subtotal || '0.00',
    }

    if (promoForm.promotion_type === 'percentage_discount') {
      payload.discount_percentage = promoForm.discount_percentage
      if (promoForm.max_discount_cap) {
        payload.max_discount_cap = promoForm.max_discount_cap
      }
    } else if (promoForm.promotion_type === 'flat_discount') {
      payload.discount_flat_amount = promoForm.discount_flat_amount
    } else if (promoForm.promotion_type === 'bxgy') {
      payload.buy_quantity = Number(promoForm.buy_quantity)
      payload.get_quantity = Number(promoForm.get_quantity)
      payload.get_discount_percentage = promoForm.get_discount_percentage
    }

    if (!isEditingPromo.value && promoForm.coupon_code) {
      payload.coupon_code = promoForm.coupon_code.trim().toUpperCase()
      if (promoForm.max_coupon_uses) {
        payload.max_coupon_uses = Number(promoForm.max_coupon_uses)
      }
    }

    if (isEditingPromo.value) {
      await api.put(`/api/v1/promotions/${editingPromoID.value}`, payload)
      feedbackBanner.value = {
        type: 'success',
        message: `Promotion '${promoForm.name}' updated successfully`,
      }
    } else {
      await api.post('/api/v1/promotions', payload)
      feedbackBanner.value = {
        type: 'success',
        message: `Promotion '${promoForm.name}' created successfully`,
      }
    }

    isPromoModalOpen.value = false
    fetchPromotionsAndCoupons()
  } catch (err: any) {
    formError.value = err.data?.message || err.message || 'Failed to save promotion'
  } finally {
    isSaving.value = false
  }
}

function openCreateCouponModal() {
  couponForm.promotion_id = promotions.value[0]?.id || ''
  couponForm.code = ''
  couponForm.max_total_uses = ''
  couponForm.max_uses_per_customer = 1
  isCouponModalOpen.value = true
}

async function saveCoupon() {
  if (!couponForm.promotion_id) {
    alert('Please select a target campaign')
    return
  }
  if (!couponForm.code.trim()) {
    alert('Coupon code is required')
    return
  }

  isSaving.value = true
  try {
    const payload: any = {
      promotion_id: couponForm.promotion_id,
      code: couponForm.code.trim().toUpperCase(),
      max_uses_per_customer: Number(couponForm.max_uses_per_customer) || 1,
    }
    if (couponForm.max_total_uses) {
      payload.max_total_uses = Number(couponForm.max_total_uses)
    }

    await api.post('/api/v1/promotions/coupons', payload)
    feedbackBanner.value = {
      type: 'success',
      message: `Coupon code '${payload.code}' generated successfully`,
    }
    isCouponModalOpen.value = false
    activeTab.value = 'coupons'
    fetchPromotionsAndCoupons()
  } catch (err: any) {
    alert(err.data?.message || err.message || 'Failed to create coupon code')
  } finally {
    isSaving.value = false
  }
}

function promptDeletePromotion(promo: any) {
  deleteTargetType.value = 'promo'
  itemToDelete.value = promo
  isDeleteModalOpen.value = true
}

function promptDeleteCoupon(coupon: any) {
  deleteTargetType.value = 'coupon'
  itemToDelete.value = coupon
  isDeleteModalOpen.value = true
}

async function executeDelete() {
  if (!itemToDelete.value) return
  isDeleting.value = true

  try {
    if (deleteTargetType.value === 'promo') {
      await api.delete(`/api/v1/promotions/${itemToDelete.value.id}`)
      feedbackBanner.value = {
        type: 'success',
        message: `Promotion '${itemToDelete.value.name}' deleted successfully`,
      }
    } else {
      await api.delete(`/api/v1/promotions/coupons/${itemToDelete.value.id}`)
      feedbackBanner.value = {
        type: 'success',
        message: `Coupon code '${itemToDelete.value.code}' deleted successfully`,
      }
    }
    isDeleteModalOpen.value = false
    itemToDelete.value = null
    fetchPromotionsAndCoupons()
  } catch (err: any) {
    feedbackBanner.value = {
      type: 'error',
      message: err.data?.message || err.message || 'Failed to delete item',
    }
  } finally {
    isDeleting.value = false
  }
}

onMounted(() => {
  fetchPromotionsAndCoupons()
})
</script>
