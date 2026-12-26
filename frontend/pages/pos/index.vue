<template>
  <div class="h-screen flex flex-col bg-neutral-100 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200 overflow-hidden font-sans select-none">
    <!-- Top Register Header Bar -->
    <header class="h-16 shrink-0 bg-primary text-white px-6 flex items-center justify-between shadow-xs z-20">
      <div class="flex items-center gap-6">
        <NuxtLink to="/" class="flex items-center gap-2 hover:opacity-90 transition-opacity">
          <div class="w-8 h-8 rounded-lg bg-white/20 flex items-center justify-center text-white">
            <i class="ri-store-3-line text-lg" />
          </div>
          <div class="flex flex-col">
            <span class="text-sm font-semibold tracking-wider font-heading leading-tight">INVOSTAR POS</span>
            <span class="text-xs font-normal text-white/70 leading-none">Downtown Flagship Store</span>
          </div>
        </NuxtLink>

        <div class="h-6 w-px bg-white/20 hidden sm:block" />

        <div class="hidden md:flex items-center gap-4 text-xs">
          <div class="flex items-center gap-2 bg-black/20 rounded-md px-4 py-2">
            <i class="ri-computer-line text-white/70" />
            <span class="font-medium text-white">{{ register.session.registerCode }}</span>
          </div>

          <div class="flex items-center gap-2 bg-black/20 rounded-md px-4 py-2">
            <i class="ri-user-smile-line text-white/70" />
            <span class="font-normal text-white">{{ register.session.cashierName }}</span>
          </div>
        </div>
      </div>

      <!-- Center status pill (Online / Offline / Queue) -->
      <div class="flex items-center gap-2">
        <div
          :class="[
            'flex items-center gap-2 px-4 py-2 rounded-full text-xs font-medium transition-colors',
            posCart.isOnline
              ? 'bg-emerald-500/20 text-emerald-100 border border-emerald-400/30'
              : 'bg-rose-500/20 text-rose-100 border border-rose-400/30',
          ]"
        >
          <span :class="['w-2 h-2 rounded-full', posCart.isOnline ? 'bg-emerald-400' : 'bg-rose-400 animate-pulse']" />
          <span>{{ posCart.isOnline ? 'Online Engine' : 'Offline Mode' }}</span>
        </div>

        <button
          v-if="posCart.offlineQueue.length > 0"
          type="button"
          class="flex items-center gap-2 px-4 py-2 rounded-full bg-amber-500/20 text-amber-200 border border-amber-400/40 text-xs font-medium hover:bg-amber-500/30 transition-colors"
          title="Click to sync offline orders"
          @click="syncOfflineOrders"
        >
          <i class="ri-refresh-line animate-spin text-sm" />
          <span>Queue ({{ posCart.offlineQueue.length }})</span>
        </button>
      </div>

      <!-- Right Action Controls -->
      <div class="flex items-center gap-2">
        <!-- Parked Carts Button (F10) -->
        <button
          type="button"
          class="flex items-center gap-2 px-4 py-2 rounded-md bg-white/10 hover:bg-white/20 text-white text-xs font-medium transition-colors relative"
          @click="showParkedModal = true"
        >
          <i class="ri-pause-circle-line text-base" />
          <span class="hidden sm:inline">Parked</span>
          <span
            v-if="posCart.parkedCarts.length > 0"
            class="px-2 py-0 text-xs rounded-full bg-amber-400 text-neutral-900 font-semibold"
          >
            {{ posCart.parkedCarts.length }}
          </span>
          <span class="hidden lg:inline text-white/60">[F10]</span>
        </button>

        <!-- Order history and returns -->
        <button
          v-can="'pos:order:view'"
          type="button"
          class="flex items-center gap-2 px-4 py-2 rounded-md bg-white/10 hover:bg-white/20 text-white text-xs font-medium transition-colors"
          @click="showReturnsDrawer = true"
        >
          <i class="ri-history-line text-base" />
          <span class="hidden sm:inline">Receipts</span>
        </button>

        <!-- Cashier Shift / Safe Drop / Z-Report -->
        <button
          type="button"
          class="flex items-center gap-2 px-4 py-2 rounded-md bg-white/10 hover:bg-white/20 text-white text-xs font-medium transition-colors"
          @click="showShiftModal = true"
        >
          <i class="ri-wallet-3-line text-base" />
          <span class="hidden sm:inline">Shift</span>
        </button>

        <!-- Calculator (F2) -->
        <button
          type="button"
          class="w-8 h-8 rounded-md bg-white/10 hover:bg-white/20 flex items-center justify-center text-white text-sm transition-colors cursor-pointer"
          title="Calculator [F2]"
          aria-label="Calculator"
          data-testid="open-calculator"
          @click="showCalculator = true"
        >
          <i class="ri-calculator-line" />
        </button>

        <!-- Keyboard Help -->
        <button
          type="button"
          class="w-8 h-8 rounded-md bg-white/10 hover:bg-white/20 flex items-center justify-center text-white text-sm transition-colors"
          title="Keyboard Shortcuts Cheat Sheet"
          @click="showHelpModal = true"
        >
          <i class="ri-keyboard-line" />
        </button>

        <!-- Exit POS to Dashboard -->
        <NuxtLink
          to="/"
          class="flex items-center gap-2 px-4 py-2 rounded-md bg-white/10 hover:bg-rose-500/40 text-white text-xs font-medium transition-colors"
          title="Return to Main ERP Dashboard"
        >
          <i class="ri-logout-box-r-line text-base" />
          <span class="hidden md:inline">Exit</span>
        </NuxtLink>
      </div>
    </header>

    <!-- POS Main Operational Body -->
    <div class="flex-1 flex overflow-hidden">
      <!-- Left Section: Catalog Launcher & Category Filters -->
      <div class="flex-1 flex flex-col border-r border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 overflow-hidden">
        <!-- Top Search Bar (F1) & Barcode Scanner Status -->
        <div class="p-4 border-b border-neutral-200 dark:border-neutral-800 flex items-center gap-4 bg-neutral-50 dark:bg-neutral-900/50">
          <div class="relative flex-1">
            <i class="ri-barcode-line absolute left-4 top-1/2 -translate-y-1/2 text-neutral-400 text-lg" />
            <input
              ref="searchInputRef"
              v-model="searchQuery"
              type="text"
              placeholder="Scan barcode or search SKU, product name... [F1]"
              class="w-full pl-8 pr-8 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 placeholder-neutral-400 text-sm focus:outline-hidden focus:border-primary focus:ring-1 focus:ring-primary"
              @keydown.enter="handleSearchEnter"
            />
            <button
              v-if="searchQuery"
              type="button"
              class="absolute right-4 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200"
              @click="searchQuery = ''"
            >
              <i class="ri-close-circle-fill text-base" />
            </button>
          </div>

          <!-- Customer Attachment Pill (F7) -->
          <button
            type="button"
            class="flex items-center gap-2 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 hover:bg-neutral-100 dark:hover:bg-neutral-700 text-xs text-neutral-700 dark:text-neutral-300 transition-colors shrink-0"
            @click="showCustomerModal = true"
          >
            <i class="ri-user-star-line text-primary text-base" />
            <span class="max-w-[140px] truncate font-medium">{{ posCart.customer.name }}</span>
            <span class="text-neutral-400 text-xs">[F7]</span>
          </button>
        </div>

        <!-- Category Horizontal Tabs -->
        <div class="px-4 py-2 border-b border-neutral-200 dark:border-neutral-800 flex items-center gap-2 overflow-x-auto bg-neutral-50/50 dark:bg-neutral-950/20">
          <button
            v-for="cat in categories"
            :key="cat.id"
            type="button"
            :class="[
              'px-4 py-2 rounded-md text-xs font-medium whitespace-nowrap transition-colors shrink-0',
              activeCategory === cat.id
                ? 'bg-primary text-white shadow-xs'
                : 'bg-white dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-700 border border-neutral-200 dark:border-neutral-700',
            ]"
            @click="activeCategory = cat.id"
          >
            <i :class="[cat.icon, 'mr-2']" />
            {{ cat.name }}
          </button>
        </div>

        <!-- Product Grid Tiles -->
        <div class="flex-1 p-4 overflow-y-auto">
          <!-- Loading skeleton -->
          <div v-if="isLoadingProducts" class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 gap-4">
            <div
              v-for="n in 10"
              :key="n"
              class="flex flex-col p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-800 animate-pulse space-y-3"
            >
              <div class="flex justify-between items-center">
                <div class="h-3 w-16 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
                <div class="h-3 w-12 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
              </div>
              <div class="h-4 w-3/4 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
              <div class="h-6 w-20 bg-neutral-200 dark:bg-neutral-700 rounded-sm mt-2" />
            </div>
          </div>

          <div v-else-if="filteredProducts.length === 0" class="h-full flex flex-col items-center justify-center text-neutral-400 py-8">
            <i class="ri-search-line text-4xl mb-2 text-neutral-300 dark:text-neutral-600" />
            <p class="text-sm font-medium">No products match your search</p>
            <p class="text-xs text-neutral-500 mt-2">Scan a hardware barcode or clear the filter query.</p>
          </div>

          <div v-else class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 gap-4">
            <button
              v-for="p in filteredProducts"
              :key="p.variantId"
              type="button"
              class="flex flex-col text-left p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-800 hover:border-primary dark:hover:border-primary hover:shadow-xs transition-all active:scale-[0.98] group relative"
              @click="addProductToCart(p)"
            >
              <div class="flex items-center justify-between w-full mb-2">
                <span class="text-xs font-mono text-neutral-400 uppercase tracking-wider">{{ p.sku }}</span>
                <span
                  :class="[
                    'text-xs px-2 py-0 rounded-full font-medium',
                    p.stock > 10
                      ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400'
                      : 'bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-400',
                  ]"
                >
                  {{ p.stock }} in stock
                </span>
              </div>

              <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 line-clamp-2 leading-snug group-hover:text-primary transition-colors">
                {{ p.name }}
              </div>

              <div class="mt-4 pt-2 border-t border-neutral-100 dark:border-neutral-700/60 flex items-end justify-between w-full">
                <div class="flex flex-col">
                  <span class="text-xs text-neutral-400 font-normal">Price</span>
                  <span class="text-base font-semibold text-neutral-900 dark:text-neutral-100 font-mono">
                    {{ money(p.basePrice) }}
                  </span>
                </div>

                <div class="w-8 h-8 rounded-md bg-neutral-100 dark:bg-neutral-700 group-hover:bg-primary group-hover:text-white flex items-center justify-center text-neutral-500 transition-colors">
                  <i class="ri-add-line text-base" />
                </div>
              </div>
            </button>
          </div>
        </div>
      </div>

      <!-- Right Section: Interactive Cart Ticket & Multi-Tender Actions -->
      <div class="w-full sm:w-96 md:w-[440px] shrink-0 flex flex-col bg-neutral-50 dark:bg-neutral-950 overflow-hidden">
        <!-- Ticket Header (Ticket ID, Customer, Clear) -->
        <div class="p-4 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-white dark:bg-neutral-900">
          <div class="flex items-center gap-2">
            <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100 font-heading">Active Ticket</span>
            <span class="text-xs px-2 py-0 rounded-full bg-primary-surface text-primary dark:bg-neutral-800 dark:text-neutral-300 font-mono">
              {{ posCart.totalItemCount }} items
            </span>
          </div>

          <div class="flex items-center gap-2">
            <!-- Park Cart Shortcut (F8) -->
            <button
              type="button"
              :disabled="posCart.items.length === 0"
              class="p-2 rounded-md text-neutral-500 hover:text-amber-600 hover:bg-neutral-100 dark:hover:bg-neutral-800 disabled:opacity-30 disabled:pointer-events-none transition-colors"
              title="Hold / Park Cart [F8]"
              @click="handleParkCart"
            >
              <i class="ri-pause-circle-line text-lg" />
            </button>

            <!-- Clear Cart -->
            <button
              type="button"
              :disabled="posCart.items.length === 0"
              class="p-2 rounded-md text-neutral-500 hover:text-rose-600 hover:bg-neutral-100 dark:hover:bg-neutral-800 disabled:opacity-30 disabled:pointer-events-none transition-colors"
              title="Void / Clear Cart"
              @click="posCart.clearCart()"
            >
              <i class="ri-delete-bin-line text-lg" />
            </button>
          </div>
        </div>

        <!-- Scrollable Ticket Items List -->
        <div class="flex-1 overflow-y-auto p-4 space-y-2">
          <div v-if="posCart.items.length === 0" class="h-full flex flex-col items-center justify-center text-neutral-400 py-8">
            <div class="w-16 h-16 rounded-full bg-neutral-200/50 dark:bg-neutral-800 flex items-center justify-center mb-4 text-neutral-400">
              <i class="ri-shopping-cart-2-line text-2xl" />
            </div>
            <p class="text-sm font-semibold text-neutral-700 dark:text-neutral-300">Ticket is empty</p>
            <p class="text-xs text-neutral-500 text-center max-w-[220px] mt-2">
              Scan barcode wedge or click catalog items to start checkout.
            </p>
          </div>

          <div
            v-for="(item, idx) in posCart.items"
            :key="item.id"
            class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 shadow-2xs flex flex-col gap-2"
          >
            <!-- Line Item Header & Remove -->
            <div class="flex items-start justify-between gap-2">
              <div class="flex-1 min-w-0">
                <div class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 truncate">
                  {{ item.name }}
                </div>
                <div class="flex items-center gap-2 mt-0">
                  <span class="text-xs font-mono text-neutral-400">{{ item.sku }}</span>
                  <span class="text-xs font-mono text-neutral-600 dark:text-neutral-400">
                    {{ money(item.price) }}
                  </span>
                </div>
              </div>

              <!-- Delete line button -->
              <button
                type="button"
                class="text-neutral-400 hover:text-rose-600 p-2 -mr-2 -mt-2 transition-colors"
                title="Remove item"
                @click="posCart.removeItem(idx)"
              >
                <i class="ri-close-line text-base" />
              </button>
            </div>

            <!-- Controls: Packaging UOM Pill + Quantity Stepper + Line Subtotal -->
            <div class="flex items-center justify-between pt-2 border-t border-neutral-100 dark:border-neutral-800">
              <!-- Packaging UOM Dropdown / Pill -->
              <div class="relative">
                <select
                  :value="item.uomCode"
                  class="text-xs font-medium bg-primary-surface dark:bg-neutral-800 text-primary dark:text-neutral-200 py-0 pl-2 pr-6 rounded-md border border-neutral-200 dark:border-neutral-700 focus:outline-hidden appearance-none cursor-pointer"
                  @change="handleUomChange(idx, $event)"
                >
                  <option
                    v-for="uom in item.packagingUnits"
                    :key="uom.code"
                    :value="uom.code"
                  >
                    {{ uom.code }} ({{ uom.name }})
                  </option>
                </select>
                <i class="ri-arrow-down-s-line absolute right-2 top-1/2 -translate-y-1/2 text-xs pointer-events-none text-primary dark:text-neutral-400" />
              </div>

              <!-- Quantity Stepper -->
              <div class="flex items-center border border-neutral-200 dark:border-neutral-700 rounded-md bg-neutral-50 dark:bg-neutral-800">
                <button
                  type="button"
                  class="w-8 h-8 flex items-center justify-center text-neutral-500 hover:text-neutral-900 dark:hover:text-white transition-colors"
                  @click="posCart.updateQuantity(idx, item.quantity - 1)"
                >
                  <i class="ri-subtract-line text-xs" />
                </button>
                <input
                  :value="item.quantity"
                  type="number"
                  min="1"
                  class="w-12 h-8 text-center text-xs font-mono font-medium bg-transparent border-x border-neutral-200 dark:border-neutral-700 text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
                  @change="handleQuantityInput(idx, $event)"
                />
                <button
                  type="button"
                  class="w-8 h-8 flex items-center justify-center text-neutral-500 hover:text-neutral-900 dark:hover:text-white transition-colors"
                  @click="posCart.updateQuantity(idx, item.quantity + 1)"
                >
                  <i class="ri-add-line text-xs" />
                </button>
              </div>

              <!-- Line Total -->
              <div class="text-right">
                <span class="text-sm font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                  {{ money(item.total) }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <!-- Ticket Summary & Discount Controls -->
        <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 space-y-2">
          <!-- Subtotal -->
          <div class="flex items-center justify-between text-xs text-neutral-600 dark:text-neutral-400">
            <span>Subtotal</span>
            <span class="font-mono text-neutral-900 dark:text-neutral-200">{{ money(posCart.subtotal) }}</span>
          </div>

          <!-- Discount Line -->
          <div v-if="posCart.discountTotal > 0" class="flex items-center justify-between text-xs text-emerald-600 dark:text-emerald-400">
            <span class="flex items-center gap-2">
              <i class="ri-coupon-3-line" />
              <span>Discount {{ posCart.appliedCoupon ? `(${posCart.appliedCoupon})` : '' }}</span>
            </span>
            <span class="font-mono">-{{ money(posCart.discountTotal) }}</span>
          </div>

          <!-- Applied Promotions Breakdown -->
          <div v-if="posCart.appliedDiscounts.length > 0" class="pl-4 space-y-0.5 border-l-2 border-emerald-500/30">
            <div
              v-for="(promo, pIdx) in posCart.appliedDiscounts"
              :key="pIdx"
              class="flex items-center justify-between text-[11px] text-emerald-700 dark:text-emerald-300"
            >
              <span class="truncate max-w-[200px]" :title="promo.description">{{ promo.promotion_name }}</span>
              <span class="font-mono">-{{ money(promo.amount) }}</span>
            </div>
          </div>

          <!-- Tax -->
          <div class="flex items-center justify-between text-xs text-neutral-600 dark:text-neutral-400">
            <span>Tax</span>
            <span class="font-mono text-neutral-900 dark:text-neutral-200">{{ money(posCart.taxTotal) }}</span>
          </div>

          <!-- High-Contrast Total Due -->
          <div class="pt-2 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
            <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">Total Due</span>
            <span class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
              {{ money(posCart.totalDue) }}
            </span>
          </div>

          <!-- Quick Action Buttons: Discount [F4], Park [F8], Pay [F9] -->
          <div class="pt-2 grid grid-cols-3 gap-2">
            <button
              type="button"
              class="px-4 py-2 rounded-md border border-neutral-200 dark:border-neutral-700 bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200/60 dark:hover:bg-neutral-700 text-xs font-medium text-neutral-700 dark:text-neutral-300 transition-colors flex items-center justify-center gap-2"
              @click="showDiscountModal = true"
            >
              <i class="ri-percent-line text-sm" />
              <span>Disc [F4]</span>
            </button>

            <button
              type="button"
              :disabled="posCart.items.length === 0"
              class="px-4 py-2 rounded-md border border-neutral-200 dark:border-neutral-700 bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200/60 dark:hover:bg-neutral-700 text-xs font-medium text-neutral-700 dark:text-neutral-300 transition-colors flex items-center justify-center gap-2 disabled:opacity-40 disabled:pointer-events-none"
              @click="handleParkCart"
            >
              <i class="ri-pause-circle-line text-sm" />
              <span>Hold [F8]</span>
            </button>

            <button
              type="button"
              :disabled="posCart.items.length === 0"
              class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-semibold shadow-xs transition-colors flex items-center justify-center gap-2 disabled:opacity-40 disabled:pointer-events-none active:scale-[0.98]"
              @click="openPaymentModal"
            >
              <i class="ri-bank-card-line text-sm" />
              <span>PAY [F9]</span>
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Modal 1: Multi-Tender Split Payment Modal (F9) -->
    <div
      v-show="showPaymentModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <!-- Modal Header -->
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-bank-card-line text-xl" />
            <span class="text-base font-semibold font-heading">Multi-Tender Payment</span>
          </div>
          <button
            type="button"
            class="text-white/80 hover:text-white text-lg p-2 transition-colors"
            @click="showPaymentModal = false"
          >
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <!-- Total & Remaining Banner -->
          <div class="grid grid-cols-3 gap-4 p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700 text-center">
            <div>
              <span class="text-xs text-neutral-500 block">Total Due</span>
              <span class="text-lg font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(posCart.totalDue) }}
              </span>
            </div>
            <div>
              <span class="text-xs text-neutral-500 block">Paid So Far</span>
              <span class="text-lg font-semibold font-mono text-primary dark:text-neutral-300">
                {{ money(posCart.totalPaid) }}
              </span>
            </div>
            <div>
              <span class="text-xs text-neutral-500 block">{{ posCart.changeDue > 0 ? 'Change Due' : 'Balance Remaining' }}</span>
              <span
                :class="[
                  'text-lg font-semibold font-mono',
                  posCart.changeDue > 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-neutral-900 dark:text-neutral-100',
                ]"
              >
                {{ money((posCart.changeDue > 0 ? posCart.changeDue : posCart.remainingDue)) }}
              </span>
            </div>
          </div>

          <!-- Payment Tender Tabs -->
          <div class="flex border-b border-neutral-200 dark:border-neutral-800 gap-2">
            <button
              v-for="t in tenderOptions"
              :key="t.id"
              type="button"
              :class="[
                'px-4 py-2 text-xs font-semibold border-b-2 transition-colors flex items-center gap-2',
                selectedTenderMethod === t.id
                  ? 'border-primary text-primary dark:text-neutral-100'
                  : 'border-transparent text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200',
              ]"
              @click="selectedTenderMethod = t.id"
            >
              <i :class="t.icon" />
              {{ t.label }}
            </button>
          </div>

          <!-- Cash Denomination Quick Buttons -->
          <div v-if="selectedTenderMethod === 'cash'" class="space-y-4">
            <div class="flex items-center gap-2">
              <input
                v-model.number="tenderAmountInput"
                type="number"
                step="0.01"
                placeholder="Amount received"
                class="flex-1 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 text-base font-mono focus:outline-hidden focus:border-primary"
              />
              <button
                type="button"
                class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium hover:bg-neutral-700 transition-colors"
                @click="addTender"
              >
                Add Tender
              </button>
            </div>

            <div class="flex flex-wrap gap-2">
              <button
                type="button"
                class="px-4 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-colors"
                @click="tenderExact"
              >
                Exact Cash ({{ money(posCart.remainingDue) }})
              </button>
              <button
                v-for="den in quickDenominations"
                :key="den"
                type="button"
                class="px-4 py-2 rounded-md bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-800 dark:text-neutral-200 text-xs font-mono font-medium transition-colors"
                @click="tenderQuickAmount(den)"
              >
                {{ branding.currencySymbol() }}{{ den }}
              </button>
            </div>
          </div>

          <!-- Card Payment -->
          <div v-else-if="selectedTenderMethod === 'card'" class="space-y-4">
            <p class="text-xs text-neutral-500">Insert, swipe or tap customer card on connected EMV terminal.</p>
            <div class="flex items-center gap-2">
              <input
                v-model="cardRefInput"
                type="text"
                placeholder="Auth approval reference code (e.g. AUTH-88219)"
                class="flex-1 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 text-xs focus:outline-hidden"
              />
              <button
                type="button"
                class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-medium transition-colors"
                @click="addCardTender"
              >
                Authorize Card
              </button>
            </div>
          </div>

          <!-- QR Code Payment -->
          <div v-else-if="selectedTenderMethod === 'qr'" class="flex flex-col items-center justify-center p-4 border border-dashed border-neutral-300 dark:border-neutral-700 rounded-lg space-y-2">
            <div class="w-32 h-32 bg-neutral-200 dark:bg-neutral-800 rounded-lg flex items-center justify-center">
              <i class="ri-qr-code-line text-6xl text-neutral-800 dark:text-neutral-200" />
            </div>
            <span class="text-xs text-neutral-500">Customer scans dynamic instant payment QR code</span>
            <button
              type="button"
              class="px-4 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-colors"
              @click="addQrTender"
            >
              Confirm QR Payment Received
            </button>
          </div>

          <!-- Store Credit -->
          <div v-else-if="selectedTenderMethod === 'credit'" class="space-y-4">
            <p class="text-xs text-neutral-500">
              Deduct from registered customer store credit ledger. Customer: <strong>{{ posCart.customer.name }}</strong>
            </p>
            <button
              type="button"
              class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-medium transition-colors"
              @click="addCreditTender"
            >
              Apply Store Credit ({{ money(posCart.remainingDue) }})
            </button>
          </div>

          <!-- Tenders Recorded Breakdown List -->
          <div v-if="posCart.payments.length > 0" class="pt-2 border-t border-neutral-200 dark:border-neutral-800 space-y-2">
            <span class="text-xs font-semibold text-neutral-700 dark:text-neutral-300">Recorded Tender Lines:</span>
            <div class="space-y-0">
              <div
                v-for="(pay, pIdx) in posCart.payments"
                :key="pIdx"
                class="flex items-center justify-between text-xs py-2 px-4 rounded-md bg-neutral-50 dark:bg-neutral-800/50"
              >
                <span class="capitalize flex items-center gap-2">
                  <i class="ri-check-line text-emerald-500" />
                  <strong>{{ pay.method }}</strong> {{ pay.reference ? `(${pay.reference})` : '' }}
                </span>
                <div class="flex items-center gap-4">
                  <span class="font-mono">{{ money(pay.amount) }}</span>
                  <button
                    type="button"
                    class="text-neutral-400 hover:text-rose-500 transition-colors"
                    @click="posCart.removePayment(pIdx)"
                  >
                    <i class="ri-close-line" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Modal Footer Actions -->
        <div
          v-if="checkoutError"
          role="alert"
          class="mx-6 mb-4 px-4 py-2 rounded-md border border-status-danger/40 bg-status-danger/10 text-xs font-medium text-neutral-800 dark:text-neutral-200 flex items-start gap-2"
        >
          <i class="ri-error-warning-line text-base text-status-danger" />
          <span>{{ checkoutError }}</span>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-neutral-700 dark:text-neutral-300 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showPaymentModal = false"
          >
            Cancel [Esc]
          </button>

          <button
            type="button"
            :disabled="posCart.totalPaid < posCart.totalDue || isFinalizing"
            class="px-6 py-2 rounded-md bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold shadow-xs disabled:opacity-40 disabled:pointer-events-none transition-colors flex items-center gap-2"
            @click="finalizeSale"
          >
            <i class="ri-check-double-line text-base" />
            <span>{{ isFinalizing ? 'Processing...' : 'Complete Checkout & Print Receipt' }}</span>
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 2: ESC/POS Thermal Receipt Preview Modal -->
    <div
      v-if="showReceiptModal && latestOrderReceipt"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-sm rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-4 py-2 bg-neutral-800 text-white flex items-center justify-between text-xs font-medium">
          <span>80mm Thermal Receipt Preview</span>
          <button type="button" @click="showReceiptModal = false">
            <i class="ri-close-line text-base" />
          </button>
        </div>

        <!-- Monospace Thermal Receipt Slip -->
        <div id="receipt-print" data-print-area="receipt" class="p-6 overflow-y-auto max-h-[70vh] font-mono text-xs text-neutral-800 dark:text-neutral-200 space-y-2 bg-neutral-50 dark:bg-neutral-950">
          <div class="text-center space-y-0">
            <img v-if="receiptLogo" :src="receiptLogo" alt="Logo" data-testid="receipt-logo" class="mx-auto mb-2 max-h-16 max-w-32 object-contain">
            <div class="font-semibold text-sm">{{ branding.data.organization_name }}</div>
            <div v-if="branding.data.address" class="whitespace-pre-line">{{ branding.data.address }}</div>
            <div v-if="branding.data.phone">Tel: {{ branding.data.phone }}</div>
            <div v-if="branding.data.tax_id">Tax ID: {{ branding.data.tax_id }}</div>
          </div>

          <div class="border-t border-dashed border-neutral-400 my-2" />

          <div class="space-y-0">
            <div>Receipt: {{ latestOrderReceipt.receiptNumber }}</div>
            <div>Date: {{ branding.formatDateTime(latestOrderReceipt.issuedAt) }}</div>
            <div>Cashier: {{ register.session.cashierName }}</div>
            <div>Register: {{ register.session.registerCode }}</div>
            <div>Customer: {{ latestOrderReceipt.customerName }}</div>
          </div>

          <div class="border-t border-dashed border-neutral-400 my-2" />

          <!-- Receipt Item Lines -->
          <div class="space-y-2">
            <div v-for="item in latestOrderReceipt.items" :key="item.id" class="flex justify-between">
              <div>
                <div>{{ item.name }}</div>
                <div class="text-neutral-500">{{ item.quantity }} x {{ branding.formatMoney(item.price) }} ({{ item.uomCode }})</div>
              </div>
              <div class="font-medium">{{ branding.formatMoney(item.total) }}</div>
            </div>
          </div>

          <div class="border-t border-dashed border-neutral-400 my-2" />

          <div class="space-y-0">
            <div class="flex justify-between">
              <span>Subtotal:</span>
              <span>{{ branding.formatMoney(latestOrderReceipt.subtotal) }}</span>
            </div>
            <div v-if="latestOrderReceipt.discountTotal > 0" class="flex justify-between text-emerald-600">
              <span>Discount:</span>
              <span>-{{ branding.formatMoney(latestOrderReceipt.discountTotal) }}</span>
            </div>
            <div class="flex justify-between">
              <span>Tax:</span>
              <span>{{ branding.formatMoney(latestOrderReceipt.taxTotal) }}</span>
            </div>
            <div class="flex justify-between font-semibold text-sm pt-2">
              <span>TOTAL DUE:</span>
              <span>{{ branding.formatMoney(latestOrderReceipt.totalDue) }}</span>
            </div>
          </div>

          <div class="border-t border-dashed border-neutral-400 my-2" />

          <div class="space-y-0">
            <div class="flex justify-between">
              <span>Amount Paid:</span>
              <span>{{ branding.formatMoney(latestOrderReceipt.totalPaid) }}</span>
            </div>
            <div class="flex justify-between font-semibold text-emerald-600">
              <span>Change Given:</span>
              <span>{{ branding.formatMoney(latestOrderReceipt.changeDue) }}</span>
            </div>
          </div>

          <div class="border-t border-dashed border-neutral-400 my-2" />

          <div class="text-center text-xs space-y-0 text-neutral-500">
            <div class="whitespace-pre-line">{{ branding.data.receipt_footer }}</div>
            <div class="pt-2 text-2xs font-mono break-all">HASH: {{ latestOrderReceipt.receiptHash }}</div>
          </div>
        </div>

        <div class="p-4 bg-white dark:bg-neutral-900 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
            @click="printThermalReceipt"
          >
            <i class="ri-printer-line mr-2" />
            Print ESC/POS
          </button>
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-semibold shadow-xs transition-colors"
            @click="showReceiptModal = false"
          >
            New Sale [Esc]
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 3: Parked Carts Modal (F10) -->
    <div
      v-show="showParkedModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-pause-circle-line text-lg" />
            <span class="text-base font-semibold font-heading">Parked Carts [F10]</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white text-lg p-2 transition-colors" @click="showParkedModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 overflow-y-auto max-h-[60vh]">
          <div v-if="posCart.parkedCarts.length === 0" class="text-center py-8 text-neutral-400">
            <i class="ri-inbox-line text-4xl mb-2 text-neutral-300 dark:text-neutral-600" />
            <p class="text-sm font-medium">No parked carts available</p>
            <p class="text-xs text-neutral-500 mt-2">Hold an active cart using [F8] to park it here.</p>
          </div>

          <div v-else class="space-y-4">
            <div
              v-for="p in posCart.parkedCarts"
              :key="p.id"
              class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-800/50 flex items-center justify-between"
            >
              <div>
                <div class="text-xs font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ p.customer.name }} &bull; {{ money(p.totalDue) }}
                </div>
                <div class="text-xs text-neutral-500 mt-0">
                  {{ p.items.length }} line items &bull; Held at {{ p.parkedAt }}
                </div>
              </div>

              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-medium transition-colors"
                  @click="resumeParked(p.id)"
                >
                  Resume
                </button>
                <button
                  type="button"
                  class="p-2 text-neutral-400 hover:text-rose-500 transition-colors"
                  title="Discard"
                  @click="posCart.removeParkedCart(p.id)"
                >
                  <i class="ri-delete-bin-line text-base" />
                </button>
              </div>
            </div>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showParkedModal = false"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <!-- Open Shift: sales are blocked until a real cashier shift exists -->
    <div
      v-if="needsShift"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/70 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center gap-2">
          <i class="ri-store-2-line text-lg" />
          <span class="text-base font-semibold font-heading">Open Cashier Shift</span>
        </div>

        <div class="p-6 space-y-4">
          <p class="text-xs font-normal text-neutral-600 dark:text-neutral-400">
            Choose the register and count the opening float. Sales are saved against this shift.
          </p>

          <div v-if="lastZReport" class="px-4 py-2 rounded-md border border-neutral-200 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-800/30 text-xs text-neutral-700 dark:text-neutral-300 space-y-2">
            <div class="font-semibold text-neutral-800 dark:text-neutral-200">Last shift closed</div>
            <div>Expected {{ money(lastZReport.expectedCash) }} · Counted {{ money(lastZReport.countedCash) }}</div>
            <div :class="lastZReport.variance === 0 ? 'text-status-success' : 'text-status-danger'">
              Variance {{ lastZReport.variance >= 0 ? '+' : '-' }}{{ money(Math.abs(lastZReport.variance)) }}
            </div>
          </div>

          <p v-if="register.sessionError" role="alert" class="px-4 py-2 rounded-md border border-status-warning/40 bg-status-warning/10 text-xs font-medium text-neutral-800 dark:text-neutral-200">
            Could not check for an open shift: {{ register.sessionError }}
          </p>

          <BaseSelect
            v-model="selectedRegisterId"
            label="Register"
            placeholder="Select a register..."
            :options="registerOptions"
            :loading="isLoadingRegisters"
          />

          <div>
            <label class="block text-xs font-medium text-neutral-600 dark:text-neutral-400 mb-2" for="opening-float">Opening float</label>
            <input
              id="opening-float"
              v-model.number="openingFloatInput"
              type="number"
              min="0"
              step="0.01"
              class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-sm text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
            />
          </div>

          <p v-if="shiftError" role="alert" class="px-4 py-2 rounded-md border border-status-danger/40 bg-status-danger/10 text-xs font-medium text-neutral-800 dark:text-neutral-200">
            {{ shiftError }}
          </p>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-neutral-700 dark:text-neutral-300 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="retryShiftCheck"
          >
            Refresh
          </button>
          <button
            type="button"
            :disabled="isOpeningShift || !selectedRegisterId"
            class="px-6 py-2 rounded-md bg-primary hover:bg-primary-hover text-primary-contrast text-xs font-semibold disabled:opacity-40 disabled:pointer-events-none transition-colors"
            @click="openShift"
          >
            {{ isOpeningShift ? 'Opening...' : 'Open Shift' }}
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 4: Cashier Shift Session & Safe Drop & Z-Report -->
    <div
      v-show="showShiftModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-wallet-3-line text-lg" />
            <span class="text-base font-semibold font-heading">Cashier Shift & Drawer Controls</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white text-lg p-2 transition-colors" @click="showShiftModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <p v-if="shiftError" role="alert" class="px-4 py-2 rounded-md border border-status-danger/40 bg-status-danger/10 text-xs font-medium text-neutral-800 dark:text-neutral-200">
            {{ shiftError }}
          </p>

          <!-- Session Statistics Grid -->
          <div class="grid grid-cols-2 gap-4">
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
              <span class="text-xs text-neutral-500 block">Opening Float</span>
              <span class="text-base font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(register.session.openingFloat) }}
              </span>
            </div>
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
              <span class="text-xs text-neutral-500 block">Total Cash In Drawer</span>
              <span class="text-base font-semibold font-mono text-emerald-600 dark:text-emerald-400">
                {{ money(register.expectedCash) }}
              </span>
            </div>
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
              <span class="text-xs text-neutral-500 block">Total Cash Sales</span>
              <span class="text-base font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(register.session.totalCashSales) }}
              </span>
            </div>
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
              <span class="text-xs text-neutral-500 block">Safe Drops (Transfers)</span>
              <span class="text-base font-semibold font-mono text-amber-600 dark:text-amber-400">
                {{ money(register.session.totalSafeDrops) }}
              </span>
            </div>
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700">
              <span class="text-xs text-neutral-500 block">Cash Refunds</span>
              <span class="text-base font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                {{ money(register.session.totalCashRefunds) }}
              </span>
            </div>
          </div>

          <!-- Safe Drop Trigger -->
          <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-800/30 space-y-2">
            <span class="text-xs font-semibold text-neutral-800 dark:text-neutral-200 block">Perform Safe Drop (Drawer to Vault)</span>
            <div class="flex items-center gap-2">
              <input
                v-model.number="safeDropAmount"
                type="number"
                step="1"
                :placeholder="branding.withCurrency('Drop amount')"
                class="flex-1 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
              />
              <button
                type="button"
                class="px-4 py-2 rounded-md bg-amber-600 hover:bg-amber-700 text-white text-xs font-medium transition-colors"
                @click="performSafeDrop"
              >
                Execute Drop
              </button>
            </div>
          </div>

          <!-- Close Session & Z-Report -->
          <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-700 bg-neutral-50 dark:bg-neutral-800/30 space-y-2">
            <span class="text-xs font-semibold text-neutral-800 dark:text-neutral-200 block">Close Cashier Session (Z-Report)</span>
            <div class="flex items-center gap-2">
              <input
                v-model.number="countedCashAmount"
                type="number"
                step="0.01"
                placeholder="Physical counted cash"
                class="flex-1 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden"
              />
              <button
                type="button"
                class="px-4 py-2 rounded-md bg-rose-600 hover:bg-rose-700 text-white text-xs font-medium transition-colors"
                @click="performCloseSession"
              >
                Close & Generate Z-Report
              </button>
            </div>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showShiftModal = false"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 5: Customer Lookup Modal (F7) -->
    <div
      v-show="showCustomerModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-user-star-line text-lg" />
            <span class="text-base font-semibold font-heading">Customer Attachment [F7]</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white text-lg p-2 transition-colors" @click="showCustomerModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <input
            v-model="customerSearchQuery"
            type="text"
            placeholder="Search customer by name or phone..."
            class="w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 text-xs focus:outline-hidden"
          />

          <div v-if="isLoadingCustomers" class="space-y-2">
            <div
              v-for="n in 4"
              :key="n"
              class="w-full p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-800/60 animate-pulse flex items-center justify-between"
            >
              <div class="space-y-2">
                <div class="h-3 w-28 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
                <div class="h-2.5 w-20 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
              </div>
              <div class="h-3 w-12 bg-neutral-200 dark:bg-neutral-700 rounded-sm" />
            </div>
          </div>

          <div v-else-if="filteredCustomers.length === 0" class="py-8 text-center text-xs text-neutral-400">
            No customers found matching search.
          </div>

          <div v-else class="space-y-2 max-h-60 overflow-y-auto">
            <button
              v-for="c in filteredCustomers"
              :key="c.id || 'guest'"
              type="button"
              class="w-full p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-800/60 hover:border-primary text-left flex items-center justify-between transition-colors"
              @click="selectCustomer(c)"
            >
              <div>
                <div class="text-xs font-semibold text-neutral-900 dark:text-neutral-100">{{ c.name }}</div>
                <div class="text-xs text-neutral-500">{{ c.phone || 'Standard Walk-In' }}</div>
              </div>
              <div v-if="c.loyaltyPoints" class="text-xs text-primary font-medium">
                {{ c.loyaltyPoints }} pts
              </div>
            </button>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="resetWalkInGuest"
          >
            Reset to Walk-In Guest
          </button>
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium transition-colors"
            @click="showCustomerModal = false"
          >
            Done
          </button>
        </div>
      </div>
    </div>

    <!-- Modal 6: Discount & Coupon Modal (F4) -->
    <div
      v-show="showDiscountModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-sm rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-percent-line text-lg" />
            <span class="text-base font-semibold font-heading">Apply Discount / Coupon [F4]</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white text-lg p-2 transition-colors" @click="showDiscountModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-4">
          <div>
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Coupon Code</label>
            <div class="flex items-center gap-2">
              <input
                v-model="couponCodeInput"
                type="text"
                placeholder="e.g. SAVE10 or PROMO20"
                class="flex-1 px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 uppercase text-xs focus:outline-hidden"
                @keyup.enter="applyCouponCode"
              />
              <button
                type="button"
                :disabled="posCart.isEvaluatingPromotions || !couponCodeInput"
                class="px-4 py-2 rounded-md bg-primary hover:bg-primary-hover text-white text-xs font-medium transition-colors disabled:opacity-50"
                @click="applyCouponCode"
              >
                <i v-if="posCart.isEvaluatingPromotions" class="ri-loader-4-line animate-spin mr-1" />
                <span>Apply</span>
              </button>
            </div>
            <p v-if="posCart.couponMessage" class="mt-2 text-xs" :class="posCart.couponValid ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'">
              <i :class="posCart.couponValid ? 'ri-checkbox-circle-line' : 'ri-error-warning-line'" class="mr-1 inline-block" />
              <span>{{ posCart.couponMessage }}</span>
            </p>
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4">
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Quick Percent Discount</label>
            <div class="grid grid-cols-4 gap-2">
              <button
                v-for="pct in [5, 10, 15, 20]"
                :key="pct"
                type="button"
                class="px-4 py-2 rounded-md bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-800 dark:text-neutral-200 text-xs font-medium transition-colors"
                @click="applyQuickDiscount(pct)"
              >
                {{ pct }}%
              </button>
            </div>
          </div>

          <button
            v-if="posCart.appliedCoupon || posCart.orderDiscountPercent > 0"
            type="button"
            class="w-full px-4 py-2 rounded-md bg-rose-50 dark:bg-rose-950/40 text-rose-600 dark:text-rose-400 border border-rose-200 dark:border-rose-900 text-xs font-medium hover:bg-rose-100 transition-colors"
            @click="posCart.removeCoupon()"
          >
            Remove Active Discount
          </button>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end">
          <button
            type="button"
            class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-700 transition-colors"
            @click="showDiscountModal = false"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <PosCalculatorModal v-model="showCalculator" />

    <!-- Modal 7: Keyboard Shortcuts Cheat Sheet (?) -->
    <div
      v-show="showHelpModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-xl overflow-hidden flex flex-col">
        <div class="px-6 py-4 bg-primary text-white flex items-center justify-between">
          <div class="flex items-center gap-2">
            <i class="ri-keyboard-line text-lg" />
            <span class="text-base font-semibold font-heading">POS Keyboard Shortcuts</span>
          </div>
          <button type="button" class="text-white/80 hover:text-white text-lg p-2 transition-colors" @click="showHelpModal = false">
            <i class="ri-close-line" />
          </button>
        </div>

        <div class="p-6 space-y-2 font-mono text-xs text-neutral-700 dark:text-neutral-300">
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F1]</span>
            <span>Focus Barcode / SKU Search</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F2]</span>
            <span>Open Calculator</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F4]</span>
            <span>Open Discount & Coupon Dialog</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F7]</span>
            <span>Customer Attachment & Loyalty</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F8]</span>
            <span>Park Active Cart (Hold Order)</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F9]</span>
            <span>Open Multi-Tender Pay Modal</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[F10]</span>
            <span>View & Recall Parked Orders</span>
          </div>
          <div class="flex justify-between py-2 border-b border-neutral-100 dark:border-neutral-800">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">[Esc]</span>
            <span>Dismiss Open Dialog or Modal</span>
          </div>
        </div>

        <div class="px-6 py-4 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end">
          <button
            type="button"
            class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium transition-colors"
            @click="showHelpModal = false"
          >
            Got it
          </button>
        </div>
      </div>
    </div>

    <PosReturnsDrawer v-model="showReturnsDrawer" @returned="fetchCatalog" />
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import { usePosCartStore, type CustomerInfo, type CartLineItem, type PackagingUnitOption } from '~/stores/posCart'
import { useRegisterStore, type ShiftSummary } from '~/stores/register'
import { useBarcodeScanner } from '~/composables/useBarcodeScanner'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'
import PosReturnsDrawer from '~/components/pos/PosReturnsDrawer.vue'
import PosCalculatorModal from '~/components/pos/PosCalculatorModal.vue'


export interface POSProductItem {
  variantId: string
  productId: string
  sku: string
  name: string
  productType?: string
  category: string
  barcode: string
  basePrice: number
  stock: number
  packagingUnits?: PackagingUnitOption[]
  taxRate?: number
}

definePageMeta({
  layout: false,
})

const api = useApi()
const toast = useToast()
const posCart = usePosCartStore()
const register = useRegisterStore()
const searchInputRef = ref<HTMLInputElement | null>(null)
const searchQuery = ref('')
const activeCategory = ref('all')
const isLoadingProducts = ref(false)
const isLoadingCustomers = ref(false)

// Modals
const showPaymentModal = ref(false)
const showReceiptModal = ref(false)
const branding = useBrandingStore()
const money = branding.formatMoney
const receiptLogo = computed(() => branding.data.logos.receipt || branding.data.logos.document)
onMounted(() => branding.load())
const showParkedModal = ref(false)
const showShiftModal = ref(false)
const showCustomerModal = ref(false)
const showDiscountModal = ref(false)
const showHelpModal = ref(false)
const showCalculator = ref(false)
const showReturnsDrawer = ref(false)

// Payment State
const selectedTenderMethod = ref<'cash' | 'card' | 'qr' | 'credit'>('cash')
const tenderAmountInput = ref<number | undefined>(undefined)
const cardRefInput = ref('')
const quickDenominations = [5, 10, 20, 50, 100]

// Shift State
const safeDropAmount = ref<number | undefined>(undefined)
const countedCashAmount = ref<number | undefined>(undefined)
const shiftError = ref('')
const checkoutError = ref('')
const isFinalizing = ref(false)
const sessionChecked = ref(false)
const isOpeningShift = ref(false)
const isLoadingRegisters = ref(false)
const selectedRegisterId = ref<string | number | null>(null)
const openingFloatInput = ref<number>(0)
const registerOptions = ref<SelectOption[]>([])
const lastZReport = ref<ShiftSummary | null>(null)

interface RegisterRow {
  id: string
  name: string
  code: string
  branch_name?: string
  is_active?: boolean
}

// Sales are blocked until a real shift exists on the server.
const needsShift = computed(() => sessionChecked.value && !register.hasOpenSession)

// Customer & Discount State
const customerSearchQuery = ref('')
const couponCodeInput = ref('')

// Thermal receipt state
interface LatestReceipt {
  receiptNumber: string
  customerName: string
  items: CartLineItem[]
  subtotal: number
  discountTotal: number
  taxTotal: number
  totalDue: number
  totalPaid: number
  changeDue: number
  receiptHash: string
  issuedAt: Date
}
const latestOrderReceipt = ref<LatestReceipt | null>(null)

// Hardware Barcode Scanner Hook
useBarcodeScanner((scannedCode) => {
  // A scan is a sale action: get the calculator out of the way and add the item.
  showCalculator.value = false
  posCart.addItemByBarcode(scannedCode)
})

// Categories definition
const categories = [
  { id: 'all', name: 'All Products', icon: 'ri-apps-line' },
  { id: 'apparel', name: 'Apparel', icon: 'ri-t-shirt-line' },
  { id: 'beverages', name: 'Beverages', icon: 'ri-cup-line' },
  { id: 'snacks', name: 'Snacks & Bakery', icon: 'ri-cake-3-line' },
  { id: 'groceries', name: 'Groceries', icon: 'ri-shopping-basket-line' },
]

// Initial / Offline Fallback Products Catalog
const initialProducts: POSProductItem[] = [
  {
    variantId: 'v1000000-0000-0000-0000-000000000001',
    productId: 'p1000000-0000-0000-0000-000000000001',
    sku: 'AP-TEE-BLK-XL',
    name: 'Classic Heather Crewneck Tee - XL',
    category: 'apparel',
    barcode: '8901234567890',
    basePrice: 24.99,
    stock: 45,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000002',
    productId: 'p1000000-0000-0000-0000-000000000001',
    sku: 'AP-TEE-NVY-L',
    name: 'Classic Heather Crewneck Tee - Navy L',
    category: 'apparel',
    barcode: '8901234567891',
    basePrice: 24.99,
    stock: 28,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000003',
    productId: 'p1000000-0000-0000-0000-000000000002',
    sku: 'BV-COL-500ML',
    name: 'Cold-Pressed Sparkling Cola 500ml',
    category: 'beverages',
    barcode: '8909876543210',
    basePrice: 3.49,
    stock: 120,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000004',
    productId: 'p1000000-0000-0000-0000-000000000003',
    sku: 'SN-CHIP-TRF-150G',
    name: 'Artisan Black Truffle Crisps 150g',
    category: 'snacks',
    barcode: '8905555444433',
    basePrice: 4.75,
    stock: 64,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000005',
    productId: 'p1000000-0000-0000-0000-000000000004',
    sku: 'AP-JNS-SLM-32',
    name: 'Premium Slim Denim Jeans (32/32)',
    category: 'apparel',
    barcode: '8906666777788',
    basePrice: 59.99,
    stock: 19,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000006',
    productId: 'p1000000-0000-0000-0000-000000000005',
    sku: 'BV-MAT-LAT-250',
    name: 'Organic Ceremonial Matcha Latte 250ml',
    category: 'beverages',
    barcode: '8907777888899',
    basePrice: 4.95,
    stock: 8,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000007',
    productId: 'p1000000-0000-0000-0000-000000000006',
    sku: 'GR-OAT-ORG-1KG',
    name: 'Rolled Organic Oats 1kg Bag',
    category: 'groceries',
    barcode: '8908888999900',
    basePrice: 6.25,
    stock: 35,
  },
  {
    variantId: 'v1000000-0000-0000-0000-000000000008',
    productId: 'p1000000-0000-0000-0000-000000000007',
    sku: 'SN-BAR-ALM-50G',
    name: 'Dark Chocolate Almond Energy Bar 50g',
    category: 'snacks',
    barcode: '8909999000011',
    basePrice: 2.25,
    stock: 140,
  },
]

// Initial / Offline Fallback Customer Directory
const initialCustomers: CustomerInfo[] = [
  { id: 'c1', name: 'Sarah Jenkins', phone: '+1 555-0182', loyaltyPoints: 340, creditBalance: 120.00 },
  { id: 'c2', name: 'Marcus Chen', phone: '+1 555-0193', loyaltyPoints: 1250, creditBalance: 50.00 },
  { id: 'c3', name: 'Elena Rostova', phone: '+1 555-0144', loyaltyPoints: 85, creditBalance: 0.00 },
  { id: 'c4', name: 'TechCorp Office Services', phone: '+1 555-0100', loyaltyPoints: 4800, creditBalance: 1500.00 },
]

const catalogProducts = ref<POSProductItem[]>(initialProducts)
const customersList = ref<CustomerInfo[]>(initialCustomers)

function transformCatalogProducts(rawProducts: any[]): POSProductItem[] {
  const list: POSProductItem[] = []
  for (const p of rawProducts) {
    const taxRate = p.tax_rate == null ? undefined : Number(p.tax_rate)
    if (Array.isArray(p.variants) && p.variants.length > 0) {
      for (const v of p.variants) {
        const barcode = (v.barcodes && v.barcodes.length > 0) ? v.barcodes[0] : (v.barcode || '')
        const packUnits: PackagingUnitOption[] = Array.isArray(v.packaging_units)
          ? v.packaging_units.map((u: any) => ({
              id: u.id || u.uom_id,
              name: u.uom_name || u.name,
              code: u.uom_code || u.code,
              conversionFactor: Number(u.conversion_factor || 1),
              priceOverride: u.custom_retail_price ? Number(u.custom_retail_price) : undefined,
            }))
          : []

        list.push({
          variantId: v.id,
          productId: p.id,
          sku: v.sku || p.sku || '',
          name: v.variant_name && v.variant_name !== 'Standard' ? `${p.name} - ${v.variant_name}` : p.name,
          productType: p.product_type || 'standard',
          taxRate,
          category: (p.category_name || 'general').toLowerCase(),
          barcode,
          basePrice: Number(v.retail_price || 0),
          stock: Number(v.stock_on_hand || 0),
          packagingUnits: packUnits,
        })
      }
    } else {
      list.push({
        variantId: p.variant_id || p.id,
        productId: p.id,
        sku: p.sku || '',
        name: p.name,
        productType: p.product_type || 'standard',
        taxRate,
        category: (p.category_name || 'general').toLowerCase(),
        barcode: p.barcode || '',
        basePrice: Number(p.retail_price || p.base_price || 0),
        stock: Number(p.stock_on_hand || 0),
        packagingUnits: [],
      })
    }
  }
  return list
}

function transformCustomers(rawCustomers: any[]): CustomerInfo[] {
  return rawCustomers.map((c: any) => ({
    id: c.id,
    name: c.name,
    phone: c.phone || '',
    loyaltyPoints: c.loyalty_points ? Number(c.loyalty_points) : 0,
    creditBalance: c.credit_limit ? Number(c.credit_limit) : (c.current_balance ? Number(c.current_balance) : 0),
  }))
}

async function fetchCatalog() {
  isLoadingProducts.value = true
  try {
    const res = await api.get<any[]>('/catalog/products?status=active')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      catalogProducts.value = transformCatalogProducts(res.data)
    }
  } catch (err) {
    console.warn('POS: using offline/fallback catalog products:', err)
  } finally {
    isLoadingProducts.value = false
  }
}

async function fetchCustomers() {
  isLoadingCustomers.value = true
  try {
    const res = await api.get<any[]>('/crm/customers')
    if (res?.success && Array.isArray(res.data) && res.data.length > 0) {
      customersList.value = transformCustomers(res.data)
    }
  } catch (err) {
    console.warn('POS: using offline/fallback customers list:', err)
  } finally {
    isLoadingCustomers.value = false
  }
}

// Tender Options definition
const tenderOptions = [
  { id: 'cash' as const, label: 'Cash Drawer', icon: 'ri-wallet-3-line' },
  { id: 'card' as const, label: 'Credit / EMV Card', icon: 'ri-bank-card-line' },
  { id: 'qr' as const, label: 'Dynamic QR / UPI', icon: 'ri-qr-code-line' },
  { id: 'credit' as const, label: 'Customer Store Credit', icon: 'ri-account-pin-box-line' },
]

// Filtered Catalog
const filteredProducts = computed(() => {
  return catalogProducts.value.filter((p) => {
    const matchesCat = activeCategory.value === 'all' || p.category === activeCategory.value
    const q = searchQuery.value.toLowerCase().trim()
    if (!q) return matchesCat

    const matchesQuery =
      p.name.toLowerCase().includes(q) ||
      p.sku.toLowerCase().includes(q) ||
      p.barcode.includes(q)

    return matchesCat && matchesQuery
  })
})

// Filtered Customers
const filteredCustomers = computed(() => {
  const q = customerSearchQuery.value.toLowerCase().trim()
  if (!q) return customersList.value
  return customersList.value.filter(
    (c) => c.name.toLowerCase().includes(q) || (c.phone && c.phone.includes(q))
  )
})

// Product & Cart Actions
function addProductToCart(p: POSProductItem) {
  posCart.addItem(p)
}

function handleSearchEnter() {
  const q = searchQuery.value.trim()
  if (!q) return

  // Check if matches barcode exactly
  const matched = catalogProducts.value.find((p) => p.barcode === q || p.sku.toLowerCase() === q.toLowerCase())
  if (matched) {
    posCart.addItem(matched)
    searchQuery.value = ''
    return
  }

  // If first filtered product exists, add it
  if (filteredProducts.value.length > 0) {
    posCart.addItem(filteredProducts.value[0])
    searchQuery.value = ''
  }
}

function handleUomChange(index: number, e: Event) {
  const target = e.target as HTMLSelectElement
  posCart.updateUOM(index, target.value)
}

function handleQuantityInput(index: number, e: Event) {
  const target = e.target as HTMLInputElement
  const val = parseInt(target.value, 10)
  posCart.updateQuantity(index, isNaN(val) ? 1 : val)
}

function handleParkCart() {
  const parked = posCart.parkActiveCart()
  if (parked) {
    // Successfully parked
  }
}

function resumeParked(id: string) {
  posCart.recallParkedCart(id)
  showParkedModal.value = false
}

// Payment Handlers
function openPaymentModal() {
  checkoutError.value = ''
  tenderAmountInput.value = undefined
  showPaymentModal.value = true
}

function tenderExact() {
  if (posCart.remainingDue > 0) {
    posCart.addPayment('cash', posCart.remainingDue)
  }
}

function tenderQuickAmount(amt: number) {
  posCart.addPayment('cash', amt)
}

function addTender() {
  if (tenderAmountInput.value && tenderAmountInput.value > 0) {
    posCart.addPayment('cash', tenderAmountInput.value)
    tenderAmountInput.value = undefined
  }
}

function addCardTender() {
  const refCode = cardRefInput.value || `EMV-${Math.floor(100000 + Math.random() * 900000)}`
  posCart.addPayment('card', posCart.remainingDue, refCode)
  cardRefInput.value = ''
}

function addQrTender() {
  posCart.addPayment('qr', posCart.remainingDue, `QR-${Date.now().toString().slice(-6)}`)
}

function addCreditTender() {
  posCart.addPayment('credit', posCart.remainingDue, 'STORE-CREDIT')
}

async function loadRegisters() {
  isLoadingRegisters.value = true
  try {
    const res = await api.get<RegisterRow[]>('/settings/registers')
    const rows = (res.success && res.data ? res.data : []).filter(r => r.is_active !== false)
    registerOptions.value = rows.map(r => ({ value: r.id, label: `${r.name} (${r.code})`, sublabel: r.branch_name }))
    if (!selectedRegisterId.value && rows.length === 1) {
      selectedRegisterId.value = rows[0].id
    }
  } catch (err) {
    shiftError.value = err instanceof Error ? err.message : 'Could not load registers'
  } finally {
    isLoadingRegisters.value = false
  }
}

async function retryShiftCheck() {
  shiftError.value = ''
  await register.loadActiveSession()
  if (!register.hasOpenSession) {
    await loadRegisters()
  }
}

async function openShift() {
  if (!selectedRegisterId.value) return
  if (!(openingFloatInput.value >= 0)) {
    shiftError.value = 'Opening float cannot be negative'
    return
  }
  isOpeningShift.value = true
  shiftError.value = ''
  try {
    await register.openSession(String(selectedRegisterId.value), openingFloatInput.value)
    lastZReport.value = null
    toast.success('Shift opened.')
  } catch (err) {
    shiftError.value = err instanceof Error ? err.message : 'Could not open the shift'
  } finally {
    isOpeningShift.value = false
  }
}

async function finalizeSale() {
  if (isFinalizing.value) return
  checkoutError.value = ''
  isFinalizing.value = true
  try {
    await runFinalizeSale()
  } finally {
    isFinalizing.value = false
  }
}

async function runFinalizeSale() {
  const itemsSnapshot = JSON.parse(JSON.stringify(posCart.items))
  const subtotalSnapshot = posCart.subtotal
  const discountSnapshot = posCart.discountTotal
  const taxSnapshot = posCart.taxTotal
  const totalDueSnapshot = posCart.totalDue
  const totalPaidSnapshot = posCart.totalPaid
  const custNameSnapshot = posCart.customer.name

  const res = await posCart.completeCheckout()
  if (!res.success) {
    // Nothing was sold: the cart and tenders are intact so the cashier can fix the problem and retry.
    checkoutError.value = res.error || 'The sale could not be completed.'
    return
  }
  if (res.success) {
    if (res.isOffline) {
      toast.warning(`Sale ${res.receiptNumber} saved on this device. It will sync when back online.`)
    } else {
      toast.success(`Sale ${res.receiptNumber} recorded.`)
    }
    latestOrderReceipt.value = {
      receiptNumber: res.receiptNumber,
      issuedAt: new Date(),
      customerName: custNameSnapshot,
      items: itemsSnapshot,
      subtotal: subtotalSnapshot,
      discountTotal: discountSnapshot,
      taxTotal: taxSnapshot,
      totalDue: totalDueSnapshot,
      totalPaid: totalPaidSnapshot,
      changeDue: res.changeDue,
      receiptHash: res.receiptHash ? `SHA-${res.receiptHash.slice(0, 8).toUpperCase()}` : (res.isOffline ? 'PENDING-SYNC' : ''),
    }

    showPaymentModal.value = false
    showReceiptModal.value = true
  }
}

function printThermalReceipt() {
  if (typeof window !== 'undefined') {
    window.print()
  }
}

// Shift Handlers
async function performSafeDrop() {
  if (!(safeDropAmount.value && safeDropAmount.value > 0)) return
  shiftError.value = ''
  try {
    await register.recordSafeDrop(safeDropAmount.value)
    safeDropAmount.value = undefined
    toast.success('Safe drop recorded.')
  } catch (err) {
    shiftError.value = err instanceof Error ? err.message : 'Could not record the safe drop'
  }
}

async function performCloseSession() {
  const counted = countedCashAmount.value ?? 0
  shiftError.value = ''
  try {
    lastZReport.value = await register.closeSession(counted)
    countedCashAmount.value = undefined
    showShiftModal.value = false
    toast.success('Shift closed.')
  } catch (err) {
    shiftError.value = err instanceof Error ? err.message : 'Could not close the shift'
  }
}

// Customer Handlers
function selectCustomer(c: CustomerInfo) {
  posCart.setCustomer(c)
  showCustomerModal.value = false
}

function resetWalkInGuest() {
  posCart.resetToGuest()
  showCustomerModal.value = false
}

// Discount Handlers
async function applyCouponCode() {
  if (couponCodeInput.value) {
    const valid = await posCart.applyCoupon(couponCodeInput.value)
    if (valid) {
      couponCodeInput.value = ''
      showDiscountModal.value = false
    }
  }
}

function applyQuickDiscount(pct: number) {
  posCart.orderDiscountPercent = pct
  showDiscountModal.value = false
}

async function syncOfflineOrders() {
  await posCart.syncOfflineQueue()
}

// Global Keyboard Navigation Listener (F1 - F10, Esc)
function handleGlobalKeys(e: KeyboardEvent) {
  // No hotkeys while the "Open shift" prompt is blocking the screen.
  if (needsShift.value) return
  // The calculator handles its own keys; other hotkeys wait until it is closed.
  if (showCalculator.value) return

  // Ignore inside inputs if not a Function key or Esc
  const isInputFocused = ['INPUT', 'TEXTAREA', 'SELECT'].includes((e.target as HTMLElement)?.tagName)

  switch (e.key) {
    case 'F2':
      e.preventDefault()
      showCalculator.value = true
      break
    case 'F1':
      e.preventDefault()
      searchInputRef.value?.focus()
      break
    case 'F4':
      e.preventDefault()
      showDiscountModal.value = true
      break
    case 'F7':
      e.preventDefault()
      showCustomerModal.value = true
      break
    case 'F8':
      e.preventDefault()
      handleParkCart()
      break
    case 'F9':
      e.preventDefault()
      if (posCart.items.length > 0) {
        openPaymentModal()
      }
      break
    case 'F10':
      e.preventDefault()
      showParkedModal.value = true
      break
    case 'Escape':
      if (showPaymentModal.value || showReceiptModal.value || showParkedModal.value || showShiftModal.value || showCustomerModal.value || showDiscountModal.value || showHelpModal.value || showReturnsDrawer.value) {
        showPaymentModal.value = false
        showReceiptModal.value = false
        showParkedModal.value = false
        showShiftModal.value = false
        showCustomerModal.value = false
        showDiscountModal.value = false
        showHelpModal.value = false
        showReturnsDrawer.value = false
      } else if (isInputFocused) {
        ;(e.target as HTMLElement)?.blur()
      }
      break
    default:
      break
  }
}

onMounted(async () => {
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', handleGlobalKeys)
  }
  fetchCatalog()
  fetchCustomers()
  await register.loadActiveSession()
  sessionChecked.value = true
  if (!register.hasOpenSession) {
    await loadRegisters()
  }
})

// After a shift closes, the prompt reappears and needs the register list again.
watch(() => register.hasOpenSession, (open) => {
  if (!open && sessionChecked.value && registerOptions.value.length === 0) {
    loadRegisters()
  }
})

watch(showCustomerModal, (val) => {
  if (val) {
    fetchCustomers()
  }
})

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleGlobalKeys)
  }
})
</script>
