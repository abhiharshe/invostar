<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-neutral-200 dark:border-neutral-800">
      <div>
        <h1 class="text-xl font-semibold text-neutral-900 dark:text-white tracking-tight">
          System Settings &amp; Administration
        </h1>
        <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
          Configure organization profiles, multi-store branches, dynamic RBAC roles, POS hardware, and fiscal policies
        </p>
      </div>

      <!-- Quick Search Bar -->
      <div class="w-full sm:w-64">
        <BaseInput
          v-model="searchQuery"
          placeholder="Filter settings..."
          prefix-icon="ri-search-line"
        />
      </div>
    </div>

    <!-- Category Grid -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      <NuxtLink
        v-for="section in filteredSections"
        :key="section.path"
        :to="section.path"
        class="group p-5 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-lg hover:border-primary dark:hover:border-primary transition-all hover:shadow-xs flex items-start gap-4"
      >
        <div class="w-10 h-10 rounded-lg bg-primary-surface dark:bg-primary/20 text-primary dark:text-primary-soft flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform">
          <i :class="[section.icon, 'text-xl']" />
        </div>
        <div class="flex-1 min-w-0">
          <div class="flex items-center justify-between">
            <h2 class="text-sm font-semibold text-neutral-900 dark:text-white group-hover:text-primary dark:group-hover:text-primary-soft transition-colors truncate">
              {{ section.title }}
            </h2>
            <i class="ri-arrow-right-s-line text-neutral-400 group-hover:translate-x-1 transition-transform" />
          </div>
          <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 line-clamp-2 leading-relaxed">
            {{ section.description }}
          </p>
        </div>
      </NuxtLink>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import BaseInput from '~/components/common/BaseInput.vue'

definePageMeta({
  layout: 'settings',
})

const searchQuery = ref('')

const sections = [
  {
    title: 'Organization Profile',
    path: '/settings/organization',
    icon: 'ri-building-line',
    description: 'Legal commercial entity, trade name, tax registration number, base currency, and fiscal start month.',
  },
  {
    title: 'Branches & Store Outlets',
    path: '/settings/branches',
    icon: 'ri-store-2-line',
    description: 'Manage retail storefronts, warehouse links, contact information, and branch-specific operational hours.',
  },
  {
    title: 'Warehouses & Locations',
    path: '/settings/warehouses',
    icon: 'ri-archive-line',
    description: 'Central distribution centers, bin locations, transit storage hubs, and stockroom allocations.',
  },
  {
    title: 'POS Terminals & Printers',
    path: '/settings/registers',
    icon: 'ri-computer-line',
    description: 'Cashier registers (`REG-01`), ESC/POS thermal printer hardware profiles (WebUSB, Network LAN, auto-cutter).',
  },
  {
    title: 'Dynamic RBAC & Roles',
    path: '/settings/roles',
    icon: 'ri-shield-user-line',
    description: 'Runtime custom role creation with granular `<domain>:<resource>:<action>` permissions and multi-branch scoping.',
  },
  {
    title: 'Staff & User Accounts',
    path: '/settings/users',
    icon: 'ri-team-line',
    description: 'Employee roster, status toggles (Active/Suspended), role assignments, and branch access control.',
  },
  {
    title: 'Units of Measure (UOM)',
    path: '/settings/uom',
    icon: 'ri-scales-3-line',
    description: 'Multi-tier conversion engine, base units, discrete vs continuous decimals, and packaging multipliers.',
  },
  {
    title: 'Taxes & Compliance',
    path: '/settings/taxes',
    icon: 'ri-percent-line',
    description: 'Tax groups, split GST/CGST/SGST rules, VAT percentages, and compound inclusive/exclusive calculations.',
  },
  {
    title: 'Fiscal Years & Periods',
    path: '/settings/fiscal-years',
    icon: 'ri-calendar-event-line',
    description: 'Accounting calendar, monthly period soft/hard lock states, and automated year-end closing entry runner.',
  },
  {
    title: 'System Preferences',
    path: '/settings/system',
    icon: 'ri-settings-3-line',
    description: '4-tier configuration settings (Invoice prefix `INV-`, scanner debounce delay, cash drawer kick, currency format).',
  },
  {
    title: 'Security & Audit Logs',
    path: '/settings/audit-logs',
    icon: 'ri-history-line',
    description: 'Immutable security event ledger recording manager overrides, logins, role adjustments, and settings changes.',
  },
]

const filteredSections = computed(() => {
  if (!searchQuery.value.trim()) return sections
  const q = searchQuery.value.toLowerCase()
  return sections.filter((s) => s.title.toLowerCase().includes(q) || s.description.toLowerCase().includes(q))
})
</script>
