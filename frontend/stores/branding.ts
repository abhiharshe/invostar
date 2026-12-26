import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useApi } from '~/composables/useApi'
import { formatDateIn, formatDateTimeIn } from '~/utils/datetime'
import { currencySymbolOf, formatMoneyIn } from '~/utils/money'

export type LogoKind = 'app' | 'document' | 'receipt'

export interface Branding {
  organization_name: string
  tax_id: string
  currency_code: string
  receipt_footer: string
  address: string
  phone: string
  email: string
  payment_instructions: string
  timezone: string
  date_format: string
  time_format: string
  logos: Partial<Record<LogoKind, string>>
}

function emptyBranding(): Branding {
  return {
    organization_name: '',
    tax_id: '',
    currency_code: '',
    receipt_footer: '',
    address: '',
    phone: '',
    email: '',
    payment_instructions: '',
    timezone: 'UTC',
    date_format: 'DD MMM YYYY',
    time_format: '12h',
    logos: {},
  }
}

/** Organization identity and locale used by the app shell and every print view. */
export const useBrandingStore = defineStore('branding', () => {
  const data = ref<Branding>(emptyBranding())

  async function load(): Promise<boolean> {
    const res = await useApi().get<Branding>('/settings/branding')
    if (res.success && res.data) data.value = res.data
    return res.success
  }

  function reset(): void {
    data.value = emptyBranding()
  }

  const formatDate = (value?: string | Date | null) => formatDateIn(value, data.value)
  const formatDateTime = (value?: string | Date | null) => formatDateTimeIn(value, data.value)

  /** A document passes its own currency; everything else is in the organization's. */
  const formatMoney = (amount?: string | number | null, currency?: string) =>
    formatMoneyIn(amount, currency || data.value.currency_code)

  const currencySymbol = (currency?: string) => currencySymbolOf(currency || data.value.currency_code)

  /** A field or column label with its currency: "Retail Price (₹)". */
  const withCurrency = (label: string, currency?: string) => {
    const symbol = currencySymbol(currency)
    return symbol ? `${label} (${symbol})` : label
  }

  return { data, load, reset, formatDate, formatDateTime, formatMoney, currencySymbol, withCurrency }
})
