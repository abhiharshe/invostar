<template>
  <aside
    :class="[
      'fixed inset-y-0 left-0 z-40 flex flex-col border-r transition-all duration-300 ease-in-out',
      'bg-neutral-50 dark:bg-neutral-950 border-neutral-200 dark:border-neutral-800',
      collapsed ? 'w-20' : 'w-64',
      isMobileOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
    ]"
    aria-label="Settings navigation"
  >
    <!-- Header: this is the settings area, with a way back to the app -->
    <div
      :class="[
        'h-16 flex items-center border-b border-neutral-200 dark:border-neutral-800 transition-all duration-300',
        collapsed ? 'justify-center px-2' : 'justify-between px-4',
      ]"
    >
      <div v-if="!collapsed" class="flex items-center gap-2 overflow-hidden">
        <div class="w-8 h-8 rounded-lg bg-primary flex items-center justify-center text-primary-contrast shrink-0 shadow-xs">
          <i class="ri-settings-4-line text-lg" />
        </div>
        <div class="flex flex-col">
          <span class="text-sm font-semibold tracking-wider text-neutral-900 dark:text-neutral-100 font-heading">
            SETTINGS
          </span>
          <span class="text-xs font-normal text-neutral-500 dark:text-neutral-400 tracking-widest uppercase">
            Administration
          </span>
        </div>
      </div>

      <button
        type="button"
        class="hidden lg:flex p-2 rounded-md text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-200/50 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
        :title="collapsed ? 'Expand sidebar' : 'Collapse sidebar'"
        @click="toggleCollapse"
      >
        <i :class="collapsed ? 'ri-menu-unfold-line text-lg' : 'ri-menu-fold-line text-base'" />
      </button>
    </div>

    <div class="px-2 pt-4">
      <NuxtLink
        to="/"
        data-testid="settings-back"
        :class="[
          'flex items-center gap-2 rounded-md px-2 py-2 text-xs font-medium transition-colors',
          'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-800/60 hover:text-neutral-900 dark:hover:text-neutral-100',
          collapsed ? 'justify-center' : '',
        ]"
        :title="collapsed ? 'Back to app' : undefined"
        @click="closeMobile"
      >
        <i class="ri-arrow-left-line text-lg shrink-0" />
        <span v-if="!collapsed">Back to app</span>
      </NuxtLink>
    </div>

    <nav class="flex-1 overflow-y-auto px-2 py-2 space-y-2" data-testid="settings-nav">
      <div v-for="group in visibleGroups" :key="group.title">
        <h5
          v-if="!collapsed"
          class="px-2 py-2 text-xs font-semibold uppercase text-neutral-500 dark:text-neutral-500"
        >
          {{ group.title }}
        </h5>
        <NuxtLink
          v-for="item in group.items"
          :key="item.to"
          :to="item.to"
          :class="[
            'flex items-center gap-2 rounded-md px-2 py-2 text-xs font-medium transition-colors group min-w-0',
            isActive(item.to)
              ? 'bg-primary-surface text-primary dark:bg-primary/20 dark:text-neutral-100 font-semibold'
              : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-800/60 hover:text-neutral-900 dark:hover:text-neutral-100',
            collapsed ? 'justify-center' : '',
          ]"
          :title="collapsed ? item.label : undefined"
          @click="closeMobile"
        >
          <i
            :class="[
              item.icon,
              'text-lg shrink-0',
              isActive(item.to) ? 'text-primary dark:text-neutral-100' : 'text-neutral-400 group-hover:text-neutral-700 dark:group-hover:text-neutral-200',
            ]"
          />
          <span v-if="!collapsed" class="truncate">{{ item.label }}</span>
        </NuxtLink>
      </div>
    </nav>

    <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400">
      <div v-if="!collapsed" class="flex items-center gap-2">
        <i class="ri-shield-keyhole-line text-status-success text-sm" />
        <span>Role-based and tenant scoped</span>
      </div>
      <div v-else class="flex justify-center">
        <i class="ri-shield-keyhole-line text-status-success text-sm" />
      </div>
    </div>
  </aside>

  <div
    v-if="isMobileOpen"
    class="fixed inset-0 z-30 bg-neutral-900/40 backdrop-blur-xs lg:hidden"
    @click="closeMobile"
  />
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useBrandingStore } from '~/stores/branding'
import { useRoute } from '#imports'
import { usePermissions } from '~/composables/usePermissions'
import { useSidebar } from '~/composables/useSidebar'

interface SettingsItem {
  label: string
  to: string
  icon: string
  permissionsAny?: string[]
}

const { isCollapsed: collapsed, isMobileOpen, toggleCollapse, closeMobile } = useSidebar()
const route = useRoute()
const { canAny } = usePermissions()

const groups: { title: string; items: SettingsItem[] }[] = [
  {
    title: 'Overview',
    items: [{ label: 'Settings Hub', to: '/settings', icon: 'ri-dashboard-line' }],
  },
  {
    title: 'Organization',
    items: [
      { label: 'Organization Profile', to: '/settings/organization', icon: 'ri-building-line', permissionsAny: ['settings:general:manage'] },
      { label: 'Branches & Stores', to: '/settings/branches', icon: 'ri-store-2-line', permissionsAny: ['settings:branch:manage'] },
      { label: 'Warehouses', to: '/settings/warehouses', icon: 'ri-archive-line', permissionsAny: ['settings:warehouse:manage'] },
      { label: 'POS Terminals', to: '/settings/registers', icon: 'ri-computer-line', permissionsAny: ['settings:register:manage'] },
    ],
  },
  {
    title: 'Access',
    items: [
      { label: 'Roles & Permissions', to: '/settings/roles', icon: 'ri-shield-user-line', permissionsAny: ['rbac:role:manage'] },
      { label: 'Staff & Users', to: '/settings/users', icon: 'ri-team-line', permissionsAny: ['rbac:user:manage'] },
    ],
  },
  {
    title: 'Finance & Catalog',
    items: [
      { label: 'Units of Measure', to: '/settings/uom', icon: 'ri-scales-3-line', permissionsAny: ['settings:uom:manage'] },
      { label: 'Taxes & Compliance', to: '/settings/taxes', icon: 'ri-percent-line', permissionsAny: ['tax:rate:view', 'tax:rate:manage'] },
      { label: 'Fiscal Years', to: '/settings/fiscal-years', icon: 'ri-calendar-event-line', permissionsAny: ['accounting:fiscal_year:manage', 'accounting:period:lock'] },
    ],
  },
  {
    title: 'System',
    items: [
      { label: 'System Preferences', to: '/settings/system', icon: 'ri-settings-3-line', permissionsAny: ['settings:general:manage'] },
      { label: 'Security & Audit Logs', to: '/settings/audit-logs', icon: 'ri-history-line', permissionsAny: ['audit:log:view'] },
    ],
  },
]

const visibleGroups = computed(() =>
  groups
    .map(g => ({ ...g, items: g.items.filter(i => canAny(i.permissionsAny)) }))
    .filter(g => g.items.length > 0),
)

function isActive(path: string): boolean {
  if (path === '/settings') return route.path === '/settings' || route.path === '/settings/'
  return route.path === path || route.path.startsWith(`${path}/`)
}

onMounted(() => useBrandingStore().load())
</script>
