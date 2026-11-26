<template>
  <div class="min-h-screen bg-neutral-100/50 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200">
    <!-- Collapsible Mobile Sidebar -->
    <AppSidebar
      :is-open="isMobileOpen"
      @close="closeMobile"
    />

    <!-- Main Content Container with dynamic left margin -->
    <div
      :class="[
        'transition-all duration-300 ease-in-out flex flex-col min-h-screen',
        isCollapsed ? 'lg:pl-20' : 'lg:pl-64',
      ]"
    >
      <!-- Top Sticky Header -->
      <AppHeader
        @toggle-sidebar="toggleMobile"
      />

      <!-- Settings Hub Container: 2-Column (Sidebar + Main Settings Canvas) -->
      <div class="flex-1 flex flex-col md:flex-row">
        <!-- Settings Sub-Navigation Sidebar -->
        <aside class="w-full md:w-64 bg-white dark:bg-neutral-900 border-r border-b md:border-b-0 border-neutral-200 dark:border-neutral-800 shrink-0 p-4 space-y-4">
          <!-- Back to Dashboard Link -->
          <NuxtLink
            to="/"
            class="flex items-center gap-2 px-3 py-2 text-xs font-medium text-neutral-600 dark:text-neutral-400 hover:text-neutral-900 dark:hover:text-white rounded-md hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
          >
            <i class="ri-arrow-left-line text-sm" />
            <span>Back to Dashboard</span>
          </NuxtLink>

          <!-- Settings Category Group -->
          <div>
            <span class="px-3 text-[11px] font-semibold uppercase tracking-wider text-neutral-400 dark:text-neutral-500">
              System Configuration
            </span>
            <nav class="mt-2 space-y-1">
              <NuxtLink
                v-for="item in navItems"
                :key="item.path"
                :to="item.path"
                class="flex items-center gap-3 px-3 py-2 text-xs font-medium rounded-md transition-colors"
                :class="
                  isActiveRoute(item.path)
                    ? 'bg-[#f3f0f5] dark:bg-[#766a7a]/20 text-[#766a7a] dark:text-[#a094a4]'
                    : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800 hover:text-neutral-900 dark:hover:text-neutral-100'
                "
              >
                <i :class="[item.icon, 'text-base shrink-0']" />
                <span class="truncate">{{ item.label }}</span>
              </NuxtLink>
            </nav>
          </div>
        </aside>

        <!-- Main Settings Page Viewport -->
        <main class="flex-1 p-6 md:p-8 max-w-6xl">
          <slot />
        </main>
      </div>

      <!-- Minimalist Footer -->
      <footer class="px-6 py-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400 flex flex-col sm:flex-row items-center justify-between gap-2">
        <span>&copy; {{ new Date().getFullYear() }} Invostar ERP &bull; System Settings Hub</span>
        <div class="flex items-center gap-2">
          <i class="ri-shield-keyhole-line text-emerald-500 text-sm" />
          <span>Dynamic RBAC &amp; Tenant Scoped</span>
        </div>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useSidebar } from '~/composables/useSidebar'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import AppHeader from '~/components/layout/AppHeader.vue'

const { isCollapsed, isMobileOpen, toggleMobile, closeMobile } = useSidebar()
const route = useRoute()

const navItems = [
  { label: 'Overview Hub', path: '/settings', icon: 'ri-dashboard-line' },
  { label: 'Organization Profile', path: '/settings/organization', icon: 'ri-building-line' },
  { label: 'Branches & Stores', path: '/settings/branches', icon: 'ri-store-2-line' },
  { label: 'Warehouses', path: '/settings/warehouses', icon: 'ri-archive-line' },
  { label: 'POS Terminals & Printers', path: '/settings/registers', icon: 'ri-computer-line' },
  { label: 'Dynamic RBAC & Roles', path: '/settings/roles', icon: 'ri-shield-user-line' },
  { label: 'Staff & Users', path: '/settings/users', icon: 'ri-team-line' },
  { label: 'Units of Measure (UOM)', path: '/settings/uom', icon: 'ri-scales-3-line' },
  { label: 'Taxes & Compliance', path: '/settings/taxes', icon: 'ri-percent-line' },
  { label: 'Fiscal Years & Periods', path: '/settings/fiscal-years', icon: 'ri-calendar-event-line' },
  { label: 'System Preferences', path: '/settings/system', icon: 'ri-settings-3-line' },
  { label: 'Security & Audit Logs', path: '/settings/audit-logs', icon: 'ri-history-line' },
]

function isActiveRoute(path: string) {
  if (path === '/settings') {
    return route.path === '/settings' || route.path === '/settings/'
  }
  return route.path.startsWith(path)
}
</script>
