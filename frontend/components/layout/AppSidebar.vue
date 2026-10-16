<template>
  <aside
    :class="[
      'fixed inset-y-0 left-0 z-40 flex flex-col border-r transition-all duration-300 ease-in-out',
      'bg-neutral-50 dark:bg-neutral-950 border-neutral-200 dark:border-neutral-800',
      collapsed ? 'w-20' : 'w-64',
      isOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
    ]"
  >
    <!-- Brand / Logo Header -->
    <div class="h-16 flex items-center justify-between px-6 border-b border-neutral-200 dark:border-neutral-800">
      <NuxtLink to="/" class="flex items-center gap-2 overflow-hidden">
        <div class="w-8 h-8 rounded-lg bg-primary flex items-center justify-center text-white shrink-0 shadow-xs">
          <i class="ri-store-3-line text-lg" />
        </div>
        <div v-if="!collapsed" class="flex flex-col">
          <span class="text-sm font-semibold tracking-wider text-neutral-900 dark:text-neutral-100 font-heading">
            INVOSTAR
          </span>
          <span class="text-xs font-normal text-neutral-400 -mt-1 tracking-widest uppercase">
            ERP & POS
          </span>
        </div>
      </NuxtLink>

      <button
        type="button"
        class="hidden lg:flex p-2 rounded-md text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-200/50 dark:hover:bg-neutral-800 transition-colors"
        @click="collapsed = !collapsed"
      >
        <i :class="collapsed ? 'ri-menu-unfold-line' : 'ri-menu-fold-line'" class="text-base" />
      </button>
    </div>

    <!-- Nav Menu Scroll Area -->
    <nav class="flex-1 overflow-y-auto p-4 space-y-6">
      <div v-for="section in filteredNavSections" :key="section.title" class="space-y-2">
        <h4
          v-if="!collapsed && section.title"
          class="px-2 text-xs font-medium uppercase tracking-wider text-neutral-400 dark:text-neutral-500"
        >
          {{ section.title }}
        </h4>

        <div class="space-y-0">
          <template v-for="item in section.items" :key="item.to">
            <NuxtLink
              v-if="can(item.permission)"
              :to="item.to"
              :class="[
                'flex items-center gap-2 rounded-md px-4 py-2 text-xs font-medium transition-colors group',
                $route.path === item.to || ($route.path.startsWith(item.to) && item.to !== '/')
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
                  $route.path === item.to || ($route.path.startsWith(item.to) && item.to !== '/')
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
    v-if="isOpen"
    class="fixed inset-0 z-30 bg-neutral-900/40 backdrop-blur-xs lg:hidden"
    @click="$emit('close')"
  />
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRoute } from '#imports'
import { usePermissions } from '~/composables/usePermissions'

interface NavItem {
  label: string
  to: string
  icon: string
  permission?: string
  badge?: string
}

interface NavSection {
  title?: string
  items: NavItem[]
}

interface Props {
  isOpen?: boolean
}

defineProps<Props>()
defineEmits<{
  (e: 'close'): void
}>()

const $route = useRoute()
const { can } = usePermissions()
const collapsed = ref(false)

const navSections: NavSection[] = [
  {
    title: 'Main',
    items: [
      { label: 'Dashboard', to: '/', icon: 'ri-dashboard-line' },
      { label: 'Web POS Terminal', to: '/pos', icon: 'ri-shopping-cart-2-line', permission: 'pos:cart:create' },
    ],
  },
  {
    title: 'Operations',
    items: [
      { label: 'Inventory & Stock', to: '/inventory', icon: 'ri-box-3-line', permission: 'inventory:stock:view' },
      { label: 'B2B Sales & Orders', to: '/sales', icon: 'ri-file-list-3-line', permission: 'sales:order:view' },
      { label: 'Procurement & GRN', to: '/procurement', icon: 'ri-truck-line', permission: 'procurement:po:view' },
      { label: 'Customers & CRM', to: '/crm', icon: 'ri-contacts-line', permission: 'crm:customer:view' },
    ],
  },
  {
    title: 'Finance & Growth',
    items: [
      { label: 'General Ledger', to: '/accounting', icon: 'ri-booklet-line', permission: 'accounting:journal:view' },
      { label: 'Promotions & Coupons', to: '/promotions', icon: 'ri-price-tag-3-line', permission: 'marketing:coupon:view' },
      { label: 'Reports & Analytics', to: '/reports', icon: 'ri-bar-chart-2-line', permission: 'report:sales:view' },
    ],
  },
  {
    title: 'Collaboration & System',
    items: [
      { label: 'WhatsApp & Messages', to: '/whatsapp', icon: 'ri-whatsapp-line', permission: 'whatsapp:chat:view' },
      { label: 'Team Chat & Tickets', to: '/support', icon: 'ri-question-answer-line', permission: 'support:ticket:view' },
      { label: 'System Settings', to: '/settings', icon: 'ri-settings-4-line', permission: 'settings:config:view' },
    ],
  },
]

const filteredNavSections = computed(() => {
  return navSections
    .map((section) => ({
      ...section,
      items: section.items.filter((item) => can(item.permission)),
    }))
    .filter((section) => section.items.length > 0)
})
</script>

