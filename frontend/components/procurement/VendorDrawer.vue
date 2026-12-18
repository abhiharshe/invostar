<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="vendor ? 'Edit Vendor' : 'Add Vendor'"
    subtitle="Supplier master record used on purchase orders and vendor bills"
    size="md"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <p v-if="errorMsg" class="text-xs font-medium text-rose-600 dark:text-rose-400">
        {{ errorMsg }}
      </p>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Vendor Name *</label>
        <input v-model="form.name" type="text" maxlength="255" required :class="inputClass" />
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Tax ID</label>
          <input v-model="form.tax_id" type="text" maxlength="50" :class="inputClass" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Terms (days)</label>
          <input v-model.number="form.payment_terms_days" type="number" min="0" max="365" step="1" :class="[inputClass, 'font-mono']" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Email</label>
          <input v-model="form.email" type="email" maxlength="255" :class="inputClass" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Phone</label>
          <input v-model="form.phone" type="text" maxlength="50" :class="inputClass" />
        </div>
      </div>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Contact Person</label>
        <input v-model="form.contact_person" type="text" maxlength="255" :class="inputClass" />
      </div>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Address</label>
        <textarea v-model="form.address" rows="3" :class="inputClass" />
      </div>
    </form>

    <template #footer>
      <div class="flex items-center justify-between w-full">
        <BaseButton variant="outline" size="sm" @click="$emit('update:modelValue', false)">
          Cancel
        </BaseButton>
        <BaseButton variant="primary" size="sm" :loading="isSaving" :disabled="!form.name.trim()" @click="submit">
          <i class="ri-check-line mr-2" />
          {{ vendor ? 'Save Changes' : 'Add Vendor' }}
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseButton from '~/components/common/BaseButton.vue'

export interface Vendor {
  id: string
  name: string
  contact_person?: string
  phone?: string
  email?: string
  tax_id?: string
  payment_terms_days: number
  address?: string
  is_active: boolean
}

const props = defineProps<{ modelValue: boolean; vendor: Vendor | null }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', v: Vendor): void
}>()

const api = useApi()
const isSaving = ref(false)
const errorMsg = ref('')
const inputClass =
  'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

const form = reactive({
  name: '', tax_id: '', payment_terms_days: 30, email: '', phone: '', contact_person: '', address: '',
})

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    errorMsg.value = ''
    const v = props.vendor
    form.name = v?.name ?? ''
    form.tax_id = v?.tax_id ?? ''
    form.payment_terms_days = v?.payment_terms_days ?? 30
    form.email = v?.email ?? ''
    form.phone = v?.phone ?? ''
    form.contact_person = v?.contact_person ?? ''
    form.address = v?.address ?? ''
  },
  { immediate: true },
)

async function submit() {
  if (!form.name.trim() || isSaving.value) return
  isSaving.value = true
  errorMsg.value = ''
  try {
    const payload = { ...form, payment_terms_days: Number(form.payment_terms_days) || 0 }
    const res = props.vendor
      ? await api.put<Vendor>(`/procurement/vendors/${props.vendor.id}`, payload)
      : await api.post<Vendor>('/procurement/vendors', payload)
    if (res?.success && res.data) {
      emit('saved', res.data)
      emit('update:modelValue', false)
    } else {
      errorMsg.value = res?.error?.message || 'Could not save the vendor.'
    }
  } catch (err: any) {
    errorMsg.value = err?.data?.error?.message || 'Could not save the vendor.'
  } finally {
    isSaving.value = false
  }
}
</script>
