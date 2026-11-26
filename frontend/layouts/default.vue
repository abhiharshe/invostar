<template>
  <div class="min-h-screen bg-neutral-100/50 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200">
    <!-- Collapsible Sidebar -->
    <AppSidebar
      :is-open="isMobileOpen"
      @close="closeMobile"
    />

    <!-- Main Content Container with dynamic left margin for sidebar -->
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

      <!-- Page Main Canvas Area -->
      <main class="flex-1 p-4 md:p-6">
        <slot />
      </main>

      <!-- Global Minimalist Footer -->
      <footer class="px-6 py-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400 flex flex-col sm:flex-row items-center justify-between gap-2">
        <span>&copy; {{ new Date().getFullYear() }} Invostar ERP. All rights reserved.</span>
        <div class="flex items-center gap-4">
          <span class="hover:text-neutral-600 dark:hover:text-neutral-300 transition-colors">Privacy Policy</span>
          <span class="hover:text-neutral-600 dark:hover:text-neutral-300 transition-colors">Documentation</span>
          <span class="hover:text-neutral-600 dark:hover:text-neutral-300 transition-colors">Status</span>
        </div>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import AppSidebar from '~/components/layout/AppSidebar.vue'
import AppHeader from '~/components/layout/AppHeader.vue'
import { useKeybindings } from '~/composables/useKeybindings'
import { useSidebar } from '~/composables/useSidebar'

const { isCollapsed, isMobileOpen, toggleMobile, closeMobile } = useSidebar()

// Initialize global keyboard shortcuts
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

