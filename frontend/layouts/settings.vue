<template>
  <div class="min-h-screen bg-neutral-100/50 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200">
    <!-- Settings has its own sidebar; the main app menu is not shown here -->
    <SettingsSidebar />

    <div
      :class="[
        'transition-all duration-300 ease-in-out flex flex-col min-h-screen',
        isCollapsed ? 'lg:pl-20' : 'lg:pl-64',
      ]"
    >
      <AppHeader @toggle-sidebar="toggleMobile" />

      <main class="flex-1 p-4 md:p-6">
        <slot />
      </main>

      <footer class="px-6 py-4 border-t border-neutral-200 dark:border-neutral-800 text-xs text-neutral-400 flex flex-col sm:flex-row items-center justify-between gap-2">
        <span>&copy; {{ new Date().getFullYear() }} Invostar ERP &bull; System Settings</span>
        <div class="flex items-center gap-2">
          <i class="ri-shield-keyhole-line text-status-success text-sm" />
          <span>Role-based &amp; tenant scoped</span>
        </div>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import SettingsSidebar from '~/components/layout/SettingsSidebar.vue'
import AppHeader from '~/components/layout/AppHeader.vue'
import { useKeybindings } from '~/composables/useKeybindings'
import { useSidebar } from '~/composables/useSidebar'

const { isCollapsed, toggleMobile } = useSidebar()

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
