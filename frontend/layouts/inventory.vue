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

      <!-- Main Inventory Page Viewport -->
      <main class="flex-1 p-4 md:p-6 min-w-0">
        <slot />
      </main>

      <!-- Minimalist Footer -->
      <footer class="px-6 py-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400 flex flex-col sm:flex-row items-center justify-between gap-2">
        <span>&copy; {{ new Date().getFullYear() }} Invostar ERP &bull; Inventory &amp; Multi-Warehouse Control</span>
        <div class="flex items-center gap-2">
          <i class="ri-database-2-line text-emerald-500 text-sm" />
          <span>Multi-Tenant &amp; Row-Locked Transactions</span>
        </div>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useKeybindings } from '~/composables/useKeybindings'
import { useSidebar } from '~/composables/useSidebar'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import AppHeader from '~/components/layout/AppHeader.vue'

const { isCollapsed, isMobileOpen, toggleMobile, closeMobile } = useSidebar()

useKeybindings([
  {
    key: 'k',
    ctrlOrMeta: true,
    description: 'Open Command Palette',
    handler: () => {
      window.dispatchEvent(new CustomEvent('toggle-command-palette'))
    },
  },
])
</script>
