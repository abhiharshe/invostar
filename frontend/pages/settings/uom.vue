<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Units of Measure (UOM) Engine
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Configure packaging hierarchies, base reference units, continuous decimals, and discrete piece conversions
        </p>
      </div>

      <BaseButton
        variant="primary"
        icon="ri-add-line"
        @click="openCreateModal"
      >
        Add Unit of Measure
      </BaseButton>
    </div>

    <!-- Feedback Message -->
    <div
      v-if="feedbackMsg"
      class="p-4 rounded-md bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center gap-2 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <i class="ri-checkbox-circle-line text-sm" />
      <span>{{ feedbackMsg }}</span>
    </div>

    <!-- UOM Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/50 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider font-medium">
            <tr>
              <th class="px-4 py-3">Category</th>
              <th class="px-4 py-3">Unit Name</th>
              <th class="px-4 py-3">Symbol</th>
              <th class="px-4 py-3">Type</th>
              <th class="px-4 py-3">Conversion Rate</th>
              <th class="px-4 py-3">Decimal Precision</th>
              <th class="px-4 py-3">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading" class="text-center py-6">
              <td colspan="7" class="py-8 text-neutral-400">Loading units of measure...</td>
            </tr>
            <tr v-else-if="uoms.length === 0" class="text-center py-6">
              <td colspan="7" class="py-8 text-neutral-400">No units configured yet.</td>
            </tr>
            <tr
              v-for="u in uoms"
              :key="u.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="px-4 py-3 font-medium text-neutral-900 dark:text-white">
                <span class="inline-flex items-center gap-1.5">
                  <i class="ri-scales-3-line text-[#766a7a]" />
                  {{ u.category_name }}
                </span>
              </td>
              <td class="px-4 py-3 font-medium text-neutral-900 dark:text-white">
                {{ u.name }}
              </td>
              <td class="px-4 py-3 font-mono text-[11px] text-neutral-600 dark:text-neutral-400">
                {{ u.symbol }}
              </td>
              <td class="px-4 py-3">
                <BaseBadge :variant="u.is_base_unit ? 'primary' : 'neutral'" size="sm">
                  {{ u.is_base_unit ? 'Base Reference' : (u.is_discrete ? 'Discrete Piece' : 'Continuous') }}
                </BaseBadge>
              </td>
              <td class="px-4 py-3 text-neutral-600 dark:text-neutral-400 font-mono">
                1 {{ u.symbol }} = {{ u.conversion_rate }} Base
              </td>
              <td class="px-4 py-3 text-neutral-500 font-mono">
                {{ u.decimal_places }} decimals
              </td>
              <td class="px-4 py-3">
                <BaseBadge :variant="u.is_active ? 'success' : 'neutral'" size="sm">
                  {{ u.is_active ? 'Active' : 'Disabled' }}
                </BaseBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Modal Drawer -->
    <BaseModal
      v-model="isModalOpen"
      title="Create Unit of Measure"
      size="md"
    >
      <form @submit.prevent="saveUOM" class="space-y-4">
        <div>
          <BaseInput
            v-model="modalForm.category_name"
            label="Category (e.g. Weight, Volume, Piece, Packaging)"
            required
            placeholder="e.g. Weight"
            prefix-icon="ri-folder-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.name"
            label="Unit Name"
            required
            placeholder="e.g. Kilogram, Box of 12, Litre"
            prefix-icon="ri-scales-line"
          />
        </div>

        <div>
          <BaseInput
            v-model="modalForm.symbol"
            label="Symbol / Abbreviation"
            required
            placeholder="e.g. kg, box-12, L"
            prefix-icon="ri-hashtag"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <BaseInput
              v-model.number="modalForm.conversion_rate"
              label="Conversion Multiplier"
              type="number"
              step="0.0001"
              required
              hint="Multiplier to base unit"
            />
          </div>

          <div>
            <BaseInput
              v-model.number="modalForm.decimal_places"
              label="Decimal Precision"
              type="number"
              min="0"
              max="4"
              required
              hint="0 for discrete items"
            />
          </div>
        </div>

        <div class="space-y-2 pt-2 border-t border-neutral-100 dark:border-neutral-800">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_base_unit"
              type="checkbox"
              class="w-4 h-4 rounded text-[#766a7a] focus:ring-[#766a7a]"
            />
            <span class="text-xs text-neutral-700 dark:text-neutral-300">Set as Base Reference Unit for this Category</span>
          </label>

          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              v-model="modalForm.is_discrete"
              type="checkbox"
              class="w-4 h-4 rounded text-[#766a7a] focus:ring-[#766a7a]"
            />
            <span class="text-xs text-neutral-700 dark:text-neutral-300">Discrete Unit (Cannot be sold in partial quantities)</span>
          </label>
        </div>
      </form>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="outline" size="sm" @click="isModalOpen = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSaving" @click="saveUOM">
            Create Unit
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseModal from '~/components/common/BaseModal.vue'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const uoms = ref<any[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const isModalOpen = ref(false)
const feedbackMsg = ref('')

const modalForm = reactive({
  category_name: 'Packaging',
  name: '',
  symbol: '',
  conversion_rate: 1.0,
  decimal_places: 0,
  is_base_unit: false,
  is_discrete: true,
})

async function fetchUOMs() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/uoms')
    if (res.success && res.data) {
      uoms.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

function openCreateModal() {
  modalForm.category_name = 'Packaging'
  modalForm.name = ''
  modalForm.symbol = ''
  modalForm.conversion_rate = 1.0
  modalForm.decimal_places = 0
  modalForm.is_base_unit = false
  modalForm.is_discrete = true
  isModalOpen.value = true
}

async function saveUOM() {
  if (!modalForm.name || !modalForm.symbol) return
  isSaving.value = true
  feedbackMsg.value = ''

  try {
    const res = await api.post('/settings/uoms', {
      category_name: modalForm.category_name,
      name: modalForm.name,
      symbol: modalForm.symbol,
      conversion_rate: modalForm.conversion_rate,
      decimal_places: modalForm.decimal_places,
      is_base_unit: modalForm.is_base_unit,
      is_discrete: modalForm.is_discrete,
    })

    if (res.success) {
      feedbackMsg.value = 'Unit of measure created successfully'
      isModalOpen.value = false
      await fetchUOMs()
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isSaving.value = false
  }
}

onMounted(() => {
  fetchUOMs()
})
</script>
