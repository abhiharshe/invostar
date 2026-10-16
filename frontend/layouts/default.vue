<template>
  <div class="min-h-screen bg-neutral-100/50 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200">
    <!-- Collapsible Sidebar -->
    <AppSidebar
      :is-open="isMobileSidebarOpen"
      @close="isMobileSidebarOpen = false"
    />

    <!-- Main Content Container with dynamic left margin for sidebar -->
    <div class="transition-all duration-300 ease-in-out lg:pl-64 flex flex-col min-h-screen">
      <!-- Top Sticky Header -->
      <AppHeader
        @toggle-sidebar="isMobileSidebarOpen = !isMobileSidebarOpen"
      />

      <!-- Page Main Canvas Area -->
      <main class="flex-1 p-6 md:p-8">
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
import { ref } from 'vue'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import AppHeader from '~/components/layout/AppHeader.vue'
import { useKeybindings } from '~/composables/useKeybindings'

const isMobileSidebarOpen = ref(false)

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

