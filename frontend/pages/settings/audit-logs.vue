<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          Security &amp; Configuration Audit Trail
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Immutable event log of administrative actions, permission overrides, security logins, and policy adjustments
        </p>
      </div>
    </div>

    <!-- Audit Logs Table -->
    <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden shadow-xs">
      <div class="p-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full sm:w-80">
          <BaseInput v-model="searchQuery" placeholder="Filter audit events..." prefix-icon="ri-search-line" />
        </div>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Timestamp</th>
              <th class="py-4 px-6 font-medium">Actor / Staff</th>
              <th class="py-4 px-6 font-medium">Action Event</th>
              <th class="py-4 px-6 font-medium">Entity Domain</th>
              <th class="py-4 px-6 font-medium">Target ID</th>
              <th class="py-4 px-6 font-medium text-right">Client IP</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-if="isLoading">
              <td colspan="6" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
            </tr>
            <tr v-else-if="filteredLogs.length === 0">
              <td colspan="6" class="py-8 text-center text-neutral-400">
                <i class="ri-history-line text-3xl mb-2 block" />
                <span>No audit events found.</span>
              </td>
            </tr>
            <tr
              v-for="log in filteredLogs"
              :key="log.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 text-neutral-500 font-mono text-xs whitespace-nowrap">
                {{ new Date(log.created_at).toLocaleString() }}
              </td>
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <i class="ri-user-follow-line text-primary" />
                  <span>{{ log.user_name }}</span>
                </div>
              </td>
              <td class="py-4 px-6">
                <span class="inline-flex items-center gap-1 font-mono text-[11px] bg-neutral-100 dark:bg-neutral-800 px-2 py-0.5 rounded text-neutral-800 dark:text-neutral-200">
                  {{ log.action }}
                </span>
              </td>
              <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400">
                {{ log.entity_type }}
              </td>
              <td class="py-4 px-6 text-neutral-400 font-mono text-xs truncate max-w-[150px]">
                {{ log.entity_id || '—' }}
              </td>
              <td class="py-4 px-6 text-right font-mono text-neutral-400 text-xs">
                {{ log.ip_address || '127.0.0.1' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseInput from '~/components/common/BaseInput.vue'

definePageMeta({
  layout: 'settings',
})

const api = useApi()
const auditLogs = ref<any[]>([])
const isLoading = ref(false)
const searchQuery = ref('')

async function fetchAuditLogs() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/settings/audit-logs')
    if (res.success && res.data) {
      auditLogs.value = res.data
    }
  } catch (err: any) {
    console.error(err)
  } finally {
    isLoading.value = false
  }
}

const filteredLogs = computed(() => {
  if (!searchQuery.value.trim()) return auditLogs.value
  const q = searchQuery.value.toLowerCase()
  return auditLogs.value.filter(
    (l) =>
      l.user_name.toLowerCase().includes(q) ||
      l.action.toLowerCase().includes(q) ||
      l.entity_type.toLowerCase().includes(q)
  )
})

onMounted(() => {
  fetchAuditLogs()
})
</script>
