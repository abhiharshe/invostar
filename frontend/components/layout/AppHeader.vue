<template>
  <header class="h-16 sticky top-0 z-30 border-b border-neutral-200 bg-white/80 backdrop-blur-md dark:border-neutral-800 dark:bg-neutral-900/80">
    <div class="h-full px-6 flex items-center justify-between gap-4">
      <!-- Left side: Mobile Toggle & Branch Selector -->
      <div class="flex items-center gap-4">
        <button
          type="button"
          class="lg:hidden p-2 rounded-md text-neutral-500 hover:text-neutral-800 hover:bg-neutral-100 dark:hover:bg-neutral-800 dark:text-neutral-400"
          @click="$emit('toggle-sidebar')"
        >
          <i class="ri-menu-line text-lg" />
        </button>

        <!-- Current Branch / Organization Badge -->
        <div class="flex items-center gap-2">
          <div class="flex items-center gap-2 px-4 py-2 rounded-lg bg-neutral-100 dark:bg-neutral-800/60 text-xs font-medium text-neutral-700 dark:text-neutral-300">
            <i class="ri-store-2-line text-primary" />
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ currentBranchName }}</span>
            <span class="text-neutral-400">/</span>
            <span class="text-neutral-500 dark:text-neutral-400">{{ currentOrgName }}</span>
          </div>

          <!-- Shift Active Indicator -->
          <BaseBadge
            v-if="isShiftActive"
            variant="success"
            size="sm"
            dot
          >
            Shift Active
          </BaseBadge>
        </div>
      </div>

      <!-- Right side: Quick Search, Theme Toggle, POS Quick Link & Profile -->
      <div class="flex items-center gap-2">
        <!-- Quick Search Trigger (Cmd+K) -->
        <button
          type="button"
          class="hidden sm:flex items-center gap-4 px-4 py-2 text-xs font-normal text-neutral-400 rounded-md border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-950/40 hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors cursor-pointer"
          @click="openCommandPalette"
        >
          <div class="flex items-center gap-2">
            <i class="ri-search-line text-neutral-400" />
            <span>Search anything...</span>
          </div>
          <kbd class="px-2 py-0 text-xs font-medium text-neutral-500 bg-neutral-200 dark:bg-neutral-800 dark:text-neutral-400 rounded">
            ⌘K
          </kbd>
        </button>

        <!-- POS Cashier Quick Launch Button -->
        <NuxtLink
          to="/pos"
          class="flex items-center gap-2 px-4 py-2 rounded-md bg-primary text-white text-xs font-medium hover:bg-primary-hover transition-colors shadow-xs"
        >
          <i class="ri-shopping-cart-2-line text-sm" />
          <span class="hidden md:inline">Open POS</span>
        </NuxtLink>

        <!-- Color Mode Switcher -->
        <button
          type="button"
          class="p-2 rounded-md text-neutral-500 hover:text-neutral-800 hover:bg-neutral-100 dark:hover:bg-neutral-800 dark:text-neutral-400 transition-colors cursor-pointer"
          :title="`Current theme: ${colorMode.preference}. Click to cycle.`"
          @click="cycleColorMode"
        >
          <i v-if="colorMode.preference === 'dark'" class="ri-moon-line text-base text-primary" />
          <i v-else-if="colorMode.preference === 'light'" class="ri-sun-line text-base text-amber-500" />
          <i v-else class="ri-computer-line text-base" />
        </button>

        <!-- User Profile Dropdown -->
        <BaseDropdown align="right">
          <template #trigger>
            <button
              type="button"
              class="flex items-center gap-2 p-0 rounded-full hover:ring-2 hover:ring-primary/20 transition-all cursor-pointer"
            >
              <div class="w-8 h-8 rounded-full bg-primary-tint text-primary border border-primary/20 flex items-center justify-center font-medium text-xs">
                {{ userInitials }}
              </div>
            </button>
          </template>

          <template #default="{ close }">
            <div class="px-4 py-2 border-b border-neutral-100 dark:border-neutral-800">
              <p class="text-xs font-semibold text-neutral-900 dark:text-neutral-100">
                {{ userName }}
              </p>
              <p class="text-xs font-normal text-neutral-500 dark:text-neutral-400 truncate">
                {{ userEmail }}
              </p>
              <div class="mt-2">
                <BaseBadge variant="primary" size="sm">
                  {{ userRole }}
                </BaseBadge>
              </div>
            </div>

            <div class="py-2">
              <NuxtLink
                to="/profile"
                class="w-full flex items-center gap-2 px-4 py-2 text-xs font-normal text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                @click="close"
              >
                <i class="ri-user-line text-sm text-neutral-400" />
                <span>My Profile</span>
              </NuxtLink>
              <NuxtLink
                to="/settings"
                class="w-full flex items-center gap-2 px-4 py-2 text-xs font-normal text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                @click="close"
              >
                <i class="ri-settings-4-line text-sm text-neutral-400" />
                <span>System Settings</span>
              </NuxtLink>
            </div>

            <div class="pt-2 border-t border-neutral-100 dark:border-neutral-800">
              <button
                type="button"
                class="w-full flex items-center gap-2 px-4 py-2 text-xs font-normal text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/30 transition-colors cursor-pointer"
                @click="() => { close(); handleLogout() }"
              >
                <i class="ri-logout-box-r-line text-sm" />
                <span>Sign Out</span>
              </button>
            </div>
          </template>
        </BaseDropdown>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useColorMode } from '#imports'
import { useAuthStore } from '~/stores/auth'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseDropdown from '~/components/common/BaseDropdown.vue'

defineEmits<{
  (e: 'toggle-sidebar'): void
  (e: 'open-command-palette'): void
}>()

const colorMode = useColorMode()
const authStore = useAuthStore()

const currentBranchName = computed(() => authStore.branchName || 'Main Downtown Store')
const currentOrgName = computed(() => authStore.organizationName || 'Invostar Retail Group')
const isShiftActive = computed(() => true) // Active cashier register session
const userName = computed(() => authStore.user?.full_name || (authStore.user as any)?.fullName || 'Alex Vance')
const userEmail = computed(() => authStore.user?.email || 'alex.vance@invostar.io')
const userRole = computed(() => authStore.user?.roles?.[0] || 'Store Manager')

const userInitials = computed(() => {
  const name = userName.value
  const parts = name.trim().split(' ')
  if (parts.length >= 2) {
    return `${parts[0][0]}${parts[1][0]}`.toUpperCase()
  }
  return name.slice(0, 2).toUpperCase()
})

function cycleColorMode() {
  const modes = ['light', 'dark', 'system'] as const
  const nextIdx = (modes.indexOf(colorMode.preference as any) + 1) % modes.length
  colorMode.preference = modes[nextIdx]
}

function openCommandPalette() {
  // Dispatches command palette toggle event
  window.dispatchEvent(new CustomEvent('toggle-command-palette'))
}

function handleLogout() {
  authStore.logout()
}
</script>

