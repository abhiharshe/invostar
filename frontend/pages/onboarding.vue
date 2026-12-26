<template>
  <div class="min-h-screen bg-neutral-100/60 dark:bg-neutral-950 flex flex-col justify-between p-4 sm:p-8 text-neutral-800 dark:text-neutral-200">
    <!-- Top Header & Brand Bar -->
    <header class="w-full max-w-4xl mx-auto flex items-center justify-between pb-6 border-b border-neutral-200 dark:border-neutral-800">
      <div class="flex items-center gap-4">
        <div class="w-10 h-10 rounded-lg bg-primary flex items-center justify-center text-white shadow-xs">
          <i class="ri-store-3-line text-xl" />
        </div>
        <div>
          <span class="text-base font-semibold tracking-wider text-neutral-900 dark:text-neutral-100 font-heading">
            INVOSTAR
          </span>
          <span class="text-xs font-normal text-neutral-500 dark:text-neutral-400 block -mt-1 tracking-widest uppercase">
            Platform Setup Wizard
          </span>
        </div>
      </div>

      <div class="flex items-center gap-2">
        <BaseBadge variant="primary" size="sm">
          Initial Boot v1.0
        </BaseBadge>
        <button
          type="button"
          class="p-2 rounded-md text-neutral-500 hover:text-neutral-800 hover:bg-neutral-200/50 dark:hover:bg-neutral-800 dark:text-neutral-400 transition-colors cursor-pointer"
          :title="`Theme: ${colorMode.value}. Click to switch.`"
          @click="cycleColorMode"
        >
          <i v-if="colorMode.value === 'dark'" class="ri-sun-line text-base text-amber-500" />
          <i v-else class="ri-moon-line text-base text-primary" />
        </button>
      </div>
    </header>

    <!-- Main Wizard Container -->
    <main class="w-full max-w-4xl mx-auto my-8">
      <!-- Stepper Indicator -->
      <div class="mb-8">
        <div class="grid grid-cols-4 gap-2 sm:gap-4">
          <div
            v-for="(s, idx) in steps"
            :key="s.title"
            :class="[
              'flex flex-col border-t-2 pt-2 transition-all',
              currentStep === idx + 1
                ? 'border-primary text-primary dark:text-neutral-100'
                : currentStep > idx + 1
                  ? 'border-emerald-500 text-emerald-600 dark:text-emerald-400'
                  : 'border-neutral-200 dark:border-neutral-800 text-neutral-400 dark:text-neutral-600',
            ]"
          >
            <div class="flex items-center gap-2">
              <span
                :class="[
                  'w-5 h-5 rounded-full flex items-center justify-center text-xs font-medium',
                  currentStep === idx + 1
                    ? 'bg-primary text-white'
                    : currentStep > idx + 1
                      ? 'bg-emerald-500 text-white'
                      : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-500',
                ]"
              >
                <i v-if="currentStep > idx + 1" class="ri-check-line text-xs font-semibold" />
                <span v-else>{{ idx + 1 }}</span>
              </span>
              <span class="text-xs font-medium truncate hidden sm:inline">{{ s.title }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Step Cards Container -->
      <BaseCard class="shadow-sm">
        <!-- Error Alert -->
        <div
          v-if="errorMessage"
          class="mb-6 p-4 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 dark:bg-rose-950/40 dark:border-rose-900 dark:text-rose-300 text-xs flex items-center gap-2"
        >
          <i class="ri-error-warning-line text-base shrink-0" />
          <span>{{ errorMessage }}</span>
        </div>

        <!-- STEP 1: Organization & Financials -->
        <div v-if="currentStep === 1" class="space-y-6">
          <div class="border-b border-neutral-100 dark:border-neutral-800 pb-4">
            <h2 class="text-lg font-semibold text-neutral-900 dark:text-neutral-100">
              Organization & Base Financials
            </h2>
            <p class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-2">
              Configure your primary company entity, fiscal calendar, and standard reporting currency.
            </p>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="form.organization_name"
              label="Legal Organization Name"
              placeholder="e.g. Apex Commercial Group LLC"
              required
              prefix-icon="ri-building-line"
              hint="Your legal trading name displayed on invoices and receipts"
            />

            <BaseInput
              v-model="form.organization_code"
              label="Organization Code"
              placeholder="e.g. APEX-01"
              required
              prefix-icon="ri-hashtag"
              hint="Unique identifier prefix for transactions (max 8 chars)"
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
                Base Currency <span class="text-rose-500">*</span>
              </label>
              <div class="relative flex items-center">
                <select
                  v-model="form.currency_code"
                  class="w-full h-10 appearance-none rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-900 px-4 pr-10 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary focus:ring-2 focus:ring-primary transition-colors cursor-pointer"
                  @change="handleCurrencyChange"
                >
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="USD">USD — US Dollar ($)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="EUR">EUR — Euro (€)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="GBP">GBP — British Pound (£)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="INR">INR — Indian Rupee (₹)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="CAD">CAD — Canadian Dollar ($)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="AUD">AUD — Australian Dollar ($)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="AED">AED — UAE Dirham (AED)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" value="SAR">SAR — Saudi Riyal (SAR)</option>
                </select>
                <div class="pointer-events-none absolute right-3 flex items-center text-neutral-400 dark:text-neutral-500">
                  <i class="ri-arrow-down-s-line text-lg" />
                </div>
              </div>
            </div>

            <BaseInput
              v-model="form.currency_symbol"
              label="Currency Symbol"
              placeholder="$"
              required
              prefix-icon="ri-wallet-3-line"
              hint="Glyph used for display in checkout"
            />

            <div>
              <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
                Fiscal Year Start Month <span class="text-rose-500">*</span>
              </label>
              <div class="relative flex items-center">
                <select
                  v-model.number="form.fiscal_year_start_month"
                  class="w-full h-10 appearance-none rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-900 px-4 pr-10 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary focus:ring-2 focus:ring-primary transition-colors cursor-pointer"
                >
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" :value="1">January (Calendar Year)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" :value="4">April (Commonwealth/India Fiscal)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" :value="7">July (US Mid-Year / Australia)</option>
                  <option class="bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100" :value="10">October (US Federal Fiscal)</option>
                </select>
                <div class="pointer-events-none absolute right-3 flex items-center text-neutral-400 dark:text-neutral-500">
                  <i class="ri-arrow-down-s-line text-lg" />
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- STEP 2: Store Location & POS Register -->
        <div v-else-if="currentStep === 2" class="space-y-6">
          <div class="border-b border-neutral-100 dark:border-neutral-800 pb-4">
            <h2 class="text-lg font-semibold text-neutral-900 dark:text-neutral-100">
              Primary Store & POS Hardware Setup
            </h2>
            <p class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-2">
              Setup your flagship branch, linked distribution warehouse, and initial checkout register terminal.
            </p>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="form.branch_name"
              label="Primary Branch / Store Name"
              placeholder="e.g. Downtown Flagship Store"
              required
              prefix-icon="ri-store-2-line"
              hint="Customer-facing store name"
            />

            <BaseInput
              v-model="form.branch_code"
              label="Store Branch Code"
              placeholder="e.g. STORE-01"
              required
              prefix-icon="ri-barcode-box-line"
              hint="Branch identifier code"
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="form.warehouse_name"
              label="Central Warehouse Name"
              placeholder="e.g. Main Distribution Warehouse"
              required
              prefix-icon="ri-box-3-line"
              hint="Physical inventory location linked to this branch"
            />

            <BaseInput
              v-model="form.register_name"
              label="Primary POS Register Counter"
              placeholder="e.g. Terminal 01 (Front Counter)"
              required
              prefix-icon="ri-computer-line"
              hint="Physical cash drawer and receipt printer station"
            />
          </div>
        </div>

        <!-- STEP 3: SuperAdmin User Credentials -->
        <div v-else-if="currentStep === 3" class="space-y-6">
          <div class="border-b border-neutral-100 dark:border-neutral-800 pb-4">
            <h2 class="text-lg font-semibold text-neutral-900 dark:text-neutral-100">
              Master SuperAdmin Credentials
            </h2>
            <p class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-2">
              Create the initial organization owner with unrestricted permissions across all branches.
            </p>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <BaseInput
              v-model="form.admin_name"
              label="Administrator Full Name"
              placeholder="e.g. Alex Vance"
              required
              prefix-icon="ri-user-line"
            />

            <BaseInput
              v-model="form.admin_email"
              type="email"
              label="Administrator Work Email"
              placeholder="admin@yourcompany.com"
              required
              prefix-icon="ri-mail-line"
              hint="Used for authentication and system alerts"
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <BaseInput
                v-model="form.admin_password"
                :type="showPassword ? 'text' : 'password'"
                label="Master Password"
                placeholder="••••••••••••"
                required
                prefix-icon="ri-lock-password-line"
                hint="Minimum 8 characters with letters, numbers, and symbols"
              />
              <div class="mt-2 flex items-center justify-between">
                <button
                  type="button"
                  class="text-xs text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200 flex items-center gap-2"
                  @click="showPassword = !showPassword"
                >
                  <i :class="showPassword ? 'ri-eye-off-line' : 'ri-eye-line'" />
                  <span>{{ showPassword ? 'Hide Password' : 'Show Password' }}</span>
                </button>

                <!-- Password Strength Meter -->
                <div class="flex items-center gap-2">
                  <span class="text-xs text-neutral-400">Strength:</span>
                  <div class="flex gap-2">
                    <span
                      v-for="i in 4"
                      :key="i"
                      :class="[
                        'w-3 h-1.5 rounded-full transition-colors',
                        passwordStrength >= i
                          ? passwordStrength <= 2
                            ? 'bg-amber-500'
                            : 'bg-emerald-500'
                          : 'bg-neutral-200 dark:bg-neutral-800',
                      ]"
                    />
                  </div>
                </div>
              </div>
            </div>

            <BaseInput
              v-model="confirmPassword"
              :type="showPassword ? 'text' : 'password'"
              label="Confirm Master Password"
              placeholder="••••••••••••"
              required
              prefix-icon="ri-lock-line"
              :error="passwordMismatch ? 'Passwords do not match' : ''"
            />
          </div>
        </div>

        <!-- STEP 4: Tax Regime & Starter Catalog Selection -->
        <div v-else-if="currentStep === 4" class="space-y-6">
          <div class="border-b border-neutral-100 dark:border-neutral-800 pb-4">
            <h2 class="text-lg font-semibold text-neutral-900 dark:text-neutral-100">
              Tax Regime & Starter Catalog Template
            </h2>
            <p class="text-xs font-normal text-neutral-500 dark:text-neutral-400 mt-2">
              Select your local tax structure and optionally seed starter SKUs to begin cashier testing immediately.
            </p>
          </div>

          <!-- Tax Scheme Selection -->
          <div>
            <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Tax Jurisdiction Regime
            </label>
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div
                v-for="tax in taxRegimes"
                :key="tax.id"
                :class="[
                  'p-4 rounded-lg border cursor-pointer transition-all',
                  form.tax_scheme === tax.id
                    ? 'border-primary bg-primary-surface/50 dark:bg-primary/20 text-neutral-900 dark:text-neutral-100 ring-1 ring-primary'
                    : 'border-neutral-200 dark:border-neutral-800 hover:border-neutral-300 dark:hover:border-neutral-700',
                ]"
                @click="form.tax_scheme = tax.id"
              >
                <div class="flex items-center justify-between">
                  <span class="text-xs font-semibold">{{ tax.name }}</span>
                  <i v-if="form.tax_scheme === tax.id" class="ri-checkbox-circle-fill text-primary text-base" />
                </div>
                <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                  {{ tax.description }}
                </p>
              </div>
            </div>
          </div>

          <!-- Starter Catalog Cards -->
          <div>
            <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Starter Product Catalog Seed
            </label>
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div
                v-for="cat in catalogTemplates"
                :key="cat.id"
                :class="[
                  'p-4 rounded-lg border cursor-pointer transition-all',
                  form.catalog_template === cat.id
                    ? 'border-primary bg-primary-surface/50 dark:bg-primary/20 text-neutral-900 dark:text-neutral-100 ring-1 ring-primary'
                    : 'border-neutral-200 dark:border-neutral-800 hover:border-neutral-300 dark:hover:border-neutral-700',
                ]"
                @click="form.catalog_template = cat.id"
              >
                <div class="flex items-center justify-between mb-2">
                  <div class="w-8 h-8 rounded-lg bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-primary text-base">
                    <i :class="cat.icon" />
                  </div>
                  <i v-if="form.catalog_template === cat.id" class="ri-checkbox-circle-fill text-primary text-base" />
                </div>
                <h4 class="text-xs font-semibold">{{ cat.title }}</h4>
                <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                  {{ cat.description }}
                </p>
              </div>
            </div>
          </div>
        </div>

        <!-- COMPLETION SCREEN -->
        <div v-else-if="currentStep === 5" class="py-8 text-center space-y-4">
          <div class="w-16 h-16 rounded-full bg-emerald-50 dark:bg-emerald-950/40 text-emerald-500 mx-auto flex items-center justify-center border border-emerald-200 dark:border-emerald-800">
            <i class="ri-checkbox-circle-line text-3xl" />
          </div>
          <h2 class="text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
            Platform Initialized Successfully!
          </h2>
          <p class="text-sm text-neutral-600 dark:text-neutral-400 max-w-md mx-auto">
            Your organization <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ form.organization_name }}</span> is ready with full dynamic RBAC, Chart of Accounts, and POS register terminals.
          </p>
          <div class="pt-4">
            <BaseButton
              variant="filled"
              size="lg"
              icon="ri-arrow-right-line"
              @click="finishAndEnter"
            >
              Enter Invostar ERP Dashboard
            </BaseButton>
          </div>
        </div>

        <!-- Navigation Action Buttons (for Steps 1 to 4) -->
        <template v-if="currentStep <= 4" #footer>
          <div class="flex items-center justify-between w-full">
            <BaseButton
              v-if="currentStep > 1"
              variant="outline"
              size="md"
              icon="ri-arrow-left-line"
              @click="currentStep--"
            >
              Back
            </BaseButton>
            <div v-else />

            <BaseButton
              v-if="currentStep < 4"
              variant="filled"
              size="md"
              :disabled="!canProceed"
              @click="goToNextStep"
            >
              <span>Next</span>
              <i class="ri-arrow-right-line ml-2" />
            </BaseButton>

            <BaseButton
              v-else
              variant="filled"
              size="md"
              :loading="isSubmitting"
              :disabled="!canProceed"
              icon="ri-rocket-line"
              @click="submitOnboarding"
            >
              Initialize Invostar Platform
            </BaseButton>
          </div>
        </template>
      </BaseCard>
    </main>

    <!-- Footer -->
    <footer class="w-full max-w-4xl mx-auto pt-6 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400 flex items-center justify-between">
      <span>Invostar High-Performance Modular ERP & Web POS</span>
      <span>PostgreSQL 16 & Jackc/pgx Driver</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive } from 'vue'
import { useRouter } from '#imports'
import { useThemeMode } from '~/composables/useThemeMode'
import { useAuthStore } from '~/stores/auth'
import { useApi } from '~/composables/useApi'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'

// Define layout as false for a full-screen standalone onboarding experience
definePageMeta({
  layout: false,
})

const router = useRouter()
const { colorMode, chooseMode } = useThemeMode()
const authStore = useAuthStore()
const api = useApi()

const currentStep = ref(1)
const isSubmitting = ref(false)
const errorMessage = ref('')
const showPassword = ref(false)
const confirmPassword = ref('')

const steps = [
  { title: 'Organization' },
  { title: 'Location & POS' },
  { title: 'SuperAdmin' },
  { title: 'Catalog & Tax' },
]

const form = reactive({
  organization_name: 'Invostar Commercial Group',
  organization_code: 'INVO-01',
  currency_code: 'USD',
  currency_symbol: '$',
  fiscal_year_start_month: 1,
  branch_name: 'Downtown Flagship Store',
  branch_code: 'STORE-01',
  warehouse_name: 'Main Distribution Warehouse',
  register_name: 'Terminal 01 (Front Counter)',
  admin_name: 'Master SuperAdmin',
  admin_email: 'admin@invostar.local',
  admin_password: '',
  tax_scheme: 'vat',
  catalog_template: 'retail_apparel',
})

const taxRegimes = [
  { id: 'vat', name: 'Standard VAT', description: 'Flat or multiple VAT percentage rates (e.g. 5%, 15%, 20%)' },
  { id: 'gst', name: 'Split GST', description: 'Dual CGST + SGST intra-state and IGST inter-state allocation' },
  { id: 'sales_tax', name: 'US / CA Sales Tax', description: 'Jurisdiction-based state, county, and local taxes' },
]

const catalogTemplates = [
  {
    id: 'retail_apparel',
    title: 'Retail & Fashion Apparel',
    description: 'Preloaded with clothing, size variants (S, M, L, XL), barcodes, and tags',
    icon: 'ri-t-shirt-line',
  },
  {
    id: 'grocery',
    title: 'Supermarket & Groceries',
    description: 'Packaged goods, beverages, produce with multi-UOM piece/box/carton rules',
    icon: 'ri-shopping-basket-line',
  },
  {
    id: 'blank',
    title: 'Blank Canvas',
    description: 'Clean empty catalog master ready for manual entry or CSV import',
    icon: 'ri-file-add-line',
  },
]

const currencySymbols: Record<string, string> = {
  USD: '$',
  EUR: '€',
  GBP: '£',
  INR: '₹',
  CAD: '$',
  AUD: '$',
  AED: 'AED',
  SAR: 'SAR',
}

function handleCurrencyChange() {
  form.currency_symbol = currencySymbols[form.currency_code] || '$'
}

function cycleColorMode() {
  chooseMode(colorMode.value === 'dark' ? 'light' : 'dark')
}

const passwordMismatch = computed(() => {
  return confirmPassword.value.length > 0 && form.admin_password !== confirmPassword.value
})

const passwordStrength = computed(() => {
  const p = form.admin_password
  if (!p) return 0
  let score = 0
  if (p.length >= 8) score++
  if (/[a-z]/.test(p) && /[A-Z]/.test(p)) score++
  if (/\d/.test(p)) score++
  if (/[^a-zA-Z0-9]/.test(p)) score++
  return score
})

const canProceed = computed(() => {
  if (currentStep.value === 1) {
    return Boolean(form.organization_name && form.organization_code && form.currency_code)
  }
  if (currentStep.value === 2) {
    return Boolean(form.branch_name && form.branch_code && form.warehouse_name && form.register_name)
  }
  if (currentStep.value === 3) {
    return Boolean(
      form.admin_name &&
      form.admin_email &&
      form.admin_password.length >= 8 &&
      form.admin_password === confirmPassword.value
    )
  }
  if (currentStep.value === 4) {
    return Boolean(form.tax_scheme && form.catalog_template)
  }
  return true
})

function goToNextStep() {
  errorMessage.value = ''
  if (currentStep.value === 3 && passwordMismatch.value) {
    errorMessage.value = 'Passwords must match'
    return
  }
  currentStep.value++
}

async function submitOnboarding() {
  errorMessage.value = ''
  isSubmitting.value = true

  try {
    const res = await api.post<any>('/onboarding/setup', form)
    if (res?.success) {
      const payload = res.data || res
      // Store user and tokens in auth store
      if (payload.user && payload.tokens) {
        authStore.setAuth(
          payload.user,
          payload.tokens,
          payload.organization?.name
        )
      }
      if (payload.branch) {
        authStore.setActiveBranch({
          id: payload.branch.id,
          name: payload.branch.name,
          code: payload.branch.code,
        })
      }
      currentStep.value = 5 // Show completion celebration screen
    } else {
      errorMessage.value = res?.error?.message || res?.message || 'Failed to initialize organization'
    }
  } catch (err: any) {
    errorMessage.value = err?.data?.error?.message || err?.data?.message || err?.message || 'Initialization request failed. Please check backend connection.'
  } finally {
    isSubmitting.value = false
  }
}

function finishAndEnter() {
  router.push('/')
}
</script>

