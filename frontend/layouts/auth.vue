<template>
  <div class="min-h-screen flex flex-col justify-between bg-neutral-50 dark:bg-neutral-950 text-neutral-800 dark:text-neutral-200 transition-colors">
    <!-- Top Navigation Bar -->
    <header class="w-full px-6 py-4 flex items-center justify-between">
      <NuxtLink to="/login" class="flex items-center gap-2 group">
        <div class="w-8 h-8 rounded-lg bg-primary flex items-center justify-center text-white shadow-xs group-hover:bg-primary-hover transition-colors">
          <i class="ri-store-3-line text-lg" />
        </div>
        <span class="text-base font-semibold tracking-tight text-neutral-900 dark:text-white">Invostar</span>
      </NuxtLink>

      <!-- Theme Switcher -->
      <button
        type="button"
        class="p-2 rounded-md text-neutral-500 hover:text-neutral-800 hover:bg-neutral-200/50 dark:hover:bg-neutral-800 dark:text-neutral-400 transition-colors cursor-pointer"
        :title="`Current theme: ${colorMode.preference}. Click to cycle.`"
        @click="cycleColorMode"
      >
        <i v-if="colorMode.preference === 'dark'" class="ri-moon-line text-base text-primary" />
        <i v-else-if="colorMode.preference === 'light'" class="ri-sun-line text-base text-amber-500" />
        <i v-else class="ri-computer-line text-base" />
      </button>
    </header>

    <!-- Center Card Canvas -->
    <main class="flex-1 flex items-center justify-center p-4 sm:p-6 md:p-8">
      <div class="w-full max-w-md">
        <slot />
      </div>
    </main>

    <!-- Minimalist Footer -->
    <footer class="w-full px-6 py-4 border-t border-neutral-200/80 dark:border-neutral-800/80 flex flex-col sm:flex-row items-center justify-between gap-2 text-xs text-neutral-400 dark:text-neutral-500">
      <div class="flex items-center gap-2">
        <i class="ri-shield-check-line text-emerald-500 text-sm" />
        <span>256-Bit Encrypted &bull; Zero-Trust Architecture</span>
      </div>
      <span>&copy; {{ new Date().getFullYear() }} Invostar ERP. All rights reserved.</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { useThemeMode } from '~/composables/useThemeMode'

const { colorMode, chooseMode } = useThemeMode()

function cycleColorMode() {
  const modes = ['light', 'dark', 'system'] as const
  const nextIdx = (modes.indexOf(colorMode.preference as any) + 1) % modes.length
  chooseMode(modes[nextIdx])
}
</script>
