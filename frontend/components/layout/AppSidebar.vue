<template>
  <aside
    :class="[
      'fixed inset-y-0 left-0 z-40 flex flex-col border-r transition-all duration-300 ease-in-out',
      'bg-neutral-50 dark:bg-neutral-950 border-neutral-200 dark:border-neutral-800',
      collapsed ? 'w-20' : 'w-64',
      isSidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
    ]"
  >
    <!-- Brand / Logo Header -->
    <div
      :class="[
        'h-16 flex items-center border-b border-neutral-200 dark:border-neutral-800 transition-all duration-300',
        collapsed ? 'justify-center px-2' : 'justify-between px-4',
      ]"
    >
      <NuxtLink
        v-if="!collapsed"
        to="/"
        class="flex items-center gap-2 overflow-hidden"
      >
        <div class="w-8 h-8 rounded-lg bg-primary flex items-center justify-center text-white shrink-0 shadow-xs">
          <i class="ri-store-3-line text-lg" />
        </div>
        <div class="flex flex-col">
          <span class="text-sm font-semibold tracking-wider text-neutral-900 dark:text-neutral-100 font-heading">
            INVOSTAR
          </span>
          <span class="text-xs font-normal text-neutral-400 -mt-1 tracking-widest uppercase">
            ERP &amp; POS
          </span>
        </div>
      </NuxtLink>

      <button
        type="button"
        class="hidden lg:flex p-2 rounded-md text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-200/50 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
        :title="collapsed ? 'Expand sidebar' : 'Collapse sidebar'"
        @click="toggleCollapse"
      >
        <i :class="collapsed ? 'ri-menu-unfold-line text-lg' : 'ri-menu-fold-line text-base'" />
      </button>
    </div>

    <!-- Nav Menu Scroll Area -->
    <nav class="flex-1 overflow-y-auto px-2 py-3 space-y-2">
      <div v-for="section in filteredNavSections" :key="section.title" class="space-y-2">
        <h5
          v-if="!collapsed && section.title"
          class="px-2 py-1 text-xs font-bold uppercase text-neutral-700 dark:text-neutral-500 border-b border-neutral-200"
        >
          {{ section.title }}
        </h5>

        <div class="space-y-0">
          <template v-for="item in section.items" :key="item.to">
            <div class="space-y-0">
              <div class="flex items-center">
                <NuxtLink
                  :to="item.to"
                  :class="[
                    'flex-1 flex items-center gap-2 rounded-md px-2 py-1 text-xs font-medium transition-colors group min-w-0',
                    isItemActive(item)
                      ? 'bg-primary-tint text-primary dark:bg-primary/20 dark:text-neutral-100 font-semibold'
                      : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200/60 dark:hover:bg-neutral-800/60 hover:text-neutral-900 dark:hover:text-neutral-100',
                    collapsed ? 'justify-center px-2' : '',
                  ]"
                  :title="collapsed ? item.label : undefined"
                >
                  <i
                    :class="[
                      item.icon,
                      'text-lg shrink-0',
                      isItemActive(item)
                        ? 'text-primary dark:text-neutral-100'
                        : 'text-neutral-400 group-hover:text-neutral-700 dark:group-hover:text-neutral-200',
                    ]"
                  />
                  <span v-if="!collapsed" class="truncate">{{ item.label }}</span>
                  <span
                    v-if="!collapsed && item.badge"
                    class="ml-auto text-xs font-medium px-2 py-0 rounded-full bg-primary text-white"
                  >
                    {{ item.badge }}
                  </span>
                </NuxtLink>

                <button
                  v-if="!collapsed && item.children?.length"
                  type="button"
                  class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 rounded-md cursor-pointer"
                  :aria-label="`Toggle ${item.label} submenu`"
                  @click="toggleGroup(item.to)"
                >
                  <i
                    :class="isGroupExpanded(item) ? 'ri-arrow-down-s-line' : 'ri-arrow-right-s-line'"
                    class="text-sm"
                  />
                </button>
              </div>

              <!-- Sub-navigation items (e.g. Inventory & Stock sections) -->
              <div
                v-if="!collapsed && item.children?.length && isGroupExpanded(item)"
                class="pl-2 mt-0 space-y-1 border-l border-neutral-200 dark:border-neutral-800 ml-2 "
              >
                <NuxtLink
                  v-for="child in filterChildren(item.children)"
                  :key="child.to"
                  :to="child.to"
                  :class="[
                    'flex items-center gap-2 rounded-md px-2 py-1 text-xs font-medium transition-colors',
                    isChildActive(child.to)
                      ? 'bg-[#f3f0f5] text-primary dark:bg-primary/20 dark:text-neutral-100 font-semibold'
                      : 'text-neutral-500 dark:text-neutral-400 hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 hover:text-neutral-900 dark:hover:text-neutral-100',
                  ]"
                >
                  <i :class="[child.icon, 'text-sm shrink-0']" />
                  <span class="truncate">{{ child.label }}</span>
                </NuxtLink>
              </div>
            </div>
          </template>
        </div>
      </div>
    </nav>

    <!-- Footer / Version tag -->
    <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400">
      <div v-if="!collapsed" class="flex items-center justify-between">
        <span class="font-normal">v1.0.0-rc</span>
        <span class="w-2 h-2 rounded-full bg-emerald-500" title="Connected" />
      </div>
      <div v-else class="flex justify-center">
        <span class="w-2 h-2 rounded-full bg-emerald-500" title="Connected" />
      </div>
    </div>
  </aside>

  <!-- Mobile Overlay Backdrop -->
  <div
    v-if="isSidebarOpen"
    class="fixed inset-0 z-30 bg-neutral-900/40 backdrop-blur-xs lg:hidden"
    @click="handleClose"
  />
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRoute } from '#imports'
import { usePermissions } from '~/composables/usePermissions'
import { useSidebar } from '~/composables/useSidebar'

interface NavChild {
  label: string
  to: string
  icon: string
  permissionsAny?: string[]
}

interface NavItem {
  label: string
  to: string
  icon: string
  permissionsAny?: string[]
  badge?: string
  children?: NavChild[]
}

interface NavSection {
  title?: string
  items: NavItem[]
}

interface Props {
  isOpen?: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  (e: 'close'): void
}>()

const { isCollapsed: collapsed, isMobileOpen, toggleCollapse, closeMobile } = useSidebar()
const isSidebarOpen = computed(() => props.isOpen ?? isMobileOpen.value)

function handleClose() {
  closeMobile()
  emit('close')
}

const $route = useRoute()
const { canAny } = usePermissions()
const expandedGroups = ref<Record<string, boolean>>({})

const navSections: NavSection[] = [
  {
    title: 'Main',
    items: [
      { label: 'Dashboard', to: '/', icon: 'ri-dashboard-line' },
      { label: 'Web POS Terminal', to: '/pos', icon: 'ri-shopping-cart-2-line', permissionsAny: ['pos:cart:view'] },
    ],
  },
  {
    title: 'Operations',
    items: [
      {
        label: 'Inventory & Stock',
        to: '/inventory',
        icon: 'ri-box-3-line',
        permissionsAny: [
          'inventory:stock:view',
          'catalog:product:view',
          'inventory:transfer:create',
          'inventory:adjust:create',
        ],
        children: [
          { label: 'Products Catalog', to: '/inventory', icon: 'ri-price-tag-3-line', permissionsAny: ['catalog:product:view'] },
          { label: 'Product Categories', to: '/inventory/categories', icon: 'ri-folder-shared-line', permissionsAny: ['catalog:product:view'] },
          { label: 'Product Groups & Combos', to: '/inventory/groups', icon: 'ri-shapes-line', permissionsAny: ['catalog:product:view'] },
          { label: 'Promotions & Coupons', to: '/inventory/promotions', icon: 'ri-coupon-3-line', permissionsAny: ['promotions:promotion:manage', 'catalog:product:view'] },
          { label: 'Stock Balances', to: '/inventory/stock', icon: 'ri-stack-line', permissionsAny: ['inventory:stock:view', 'inventory:adjust:create'] },
          { label: 'Stock Transfers', to: '/inventory/transfers', icon: 'ri-exchange-line', permissionsAny: ['inventory:stock:view', 'inventory:transfer:create', 'inventory:transfer:approve', 'inventory:transfer:receive'] },
          { label: 'Stock Ledger', to: '/inventory/ledger', icon: 'ri-history-line', permissionsAny: ['inventory:ledger:view'] },
        ],
      },
      {
        label: 'B2B Sales & Orders',
        to: '/sales',
        icon: 'ri-file-list-3-line',
        permissionsAny: ['invoicing:invoice:view', 'invoicing:invoice:create', 'invoicing:quote:view', 'invoicing:quote:create', 'invoicing:invoice:approve'],
      },
      {
        label: 'Procurement & GRN',
        to: '/procurement',
        icon: 'ri-truck-line',
        permissionsAny: ['procurement:po:view', 'procurement:po:create', 'procurement:grn:view', 'procurement:grn:create', 'procurement:bill:view', 'procurement:bill:record', 'procurement:vendor:view'],
      },
      {
        label: 'Customers & CRM',
        to: '/crm',
        icon: 'ri-contacts-line',
        permissionsAny: ['crm:customer:view', 'crm:customer:manage', 'invoicing:invoice:view', 'invoicing:quote:view', 'pos:cart:view'],
      },
    ],
  },
  {
    title: 'Finance & Growth',
    items: [
      {
        label: 'General Ledger',
        to: '/accounting',
        icon: 'ri-booklet-line',
        permissionsAny: ['accounting:journal:view', 'accounting:report:financial', 'accounting:asset:view'],
      },
      {
        label: 'Reports & Analytics',
        to: '/reports',
        icon: 'ri-bar-chart-2-line',
        permissionsAny: ['reports:analytics:view', 'accounting:report:financial'],
      },
    ],
  },
  {
    title: 'Collaboration & System',
    items: [
      {
        label: 'WhatsApp & Messages',
        to: '/whatsapp',
        icon: 'ri-whatsapp-line',
        permissionsAny: ['whatsapp:message:send', 'whatsapp:template:manage'],
      },
      {
        label: 'Team Chat & Tickets',
        to: '/support',
        icon: 'ri-question-answer-line',
        permissionsAny: ['tickets:ticket:view', 'tickets:ticket:manage', 'chat:channel:create', 'chat:message:view', 'chat:message:send'],
      },
      {
        label: 'System Settings',
        to: '/settings',
        icon: 'ri-settings-4-line',
        permissionsAny: [
          'settings:general:manage',
          'settings:branch:manage',
          'settings:warehouse:manage',
          'settings:register:manage',
          'settings:uom:manage',
          'tax:rate:view',
          'tax:rate:manage',
          'accounting:fiscal_year:manage',
          'accounting:period:lock',
          'audit:log:view',
          'rbac:role:manage',
          'rbac:user:manage',
        ],
        children: [
          { label: 'Overview Hub', to: '/settings', icon: 'ri-dashboard-line' },
          { label: 'Organization Profile', to: '/settings/organization', icon: 'ri-building-line', permissionsAny: ['settings:general:manage'] },
          { label: 'Branches & Stores', to: '/settings/branches', icon: 'ri-store-2-line', permissionsAny: ['settings:branch:manage'] },
          { label: 'Warehouses', to: '/settings/warehouses', icon: 'ri-archive-line', permissionsAny: ['settings:warehouse:manage'] },
          { label: 'POS Terminals', to: '/settings/registers', icon: 'ri-computer-line', permissionsAny: ['settings:register:manage'] },
          { label: 'Dynamic RBAC & Roles', to: '/settings/roles', icon: 'ri-shield-user-line', permissionsAny: ['rbac:role:manage'] },
          { label: 'Staff & Users', to: '/settings/users', icon: 'ri-team-line', permissionsAny: ['rbac:user:manage'] },
          { label: 'Units of Measure', to: '/settings/uom', icon: 'ri-scales-3-line', permissionsAny: ['settings:uom:manage'] },
          { label: 'Taxes & Compliance', to: '/settings/taxes', icon: 'ri-percent-line', permissionsAny: ['tax:rate:view', 'tax:rate:manage'] },
          { label: 'Fiscal Years', to: '/settings/fiscal-years', icon: 'ri-calendar-event-line', permissionsAny: ['accounting:fiscal_year:manage', 'accounting:period:lock'] },
          { label: 'System Preferences', to: '/settings/system', icon: 'ri-settings-3-line', permissionsAny: ['settings:general:manage'] },
          { label: 'Security & Audit Logs', to: '/settings/audit-logs', icon: 'ri-history-line', permissionsAny: ['audit:log:view'] },
        ],
      },
    ],
  },
]

const filteredNavSections = computed(() => {
  return navSections
    .map((section) => ({
      ...section,
      items: section.items.filter((item) => canAny(item.permissionsAny)),
    }))
    .filter((section) => section.items.length > 0)
})

function filterChildren(children: NavChild[]) {
  return children.filter((child) => canAny(child.permissionsAny))
}

function isItemActive(item: NavItem): boolean {
  if (item.to === '/') {
    return $route.path === '/'
  }
  return $route.path === item.to || $route.path.startsWith(`${item.to}/`)
}

function isChildActive(path: string): boolean {
  if (path === '/inventory') {
    return $route.path === '/inventory' || $route.path === '/inventory/'
  }
  if (path === '/settings') {
    return $route.path === '/settings' || $route.path === '/settings/'
  }
  return $route.path === path || $route.path.startsWith(`${path}/`)
}

function isGroupExpanded(item: NavItem): boolean {
  if (expandedGroups.value[item.to] !== undefined) {
    return expandedGroups.value[item.to]
  }
  return isItemActive(item)
}

function toggleGroup(to: string) {
  const currentlyOpen = expandedGroups.value[to] !== undefined
    ? expandedGroups.value[to]
    : $route.path === to || $route.path.startsWith(`${to}/`)
  expandedGroups.value[to] = !currentlyOpen
}
</script>
