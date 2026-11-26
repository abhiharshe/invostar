import { vi } from 'vitest'
import * as vue from 'vue'

// Make Vue globals accessible in Nuxt style
for (const [key, val] of Object.entries(vue)) {
  ;(globalThis as any)[key] = val
}

// In-memory cookie store
const cookieStore = new Map<string, any>()

export function createMockCookie<T = any>(key: string, initialValue?: T) {
  if (!cookieStore.has(key)) {
    cookieStore.set(key, vue.ref<T | null>(initialValue ?? null))
  }
  return cookieStore.get(key)
}

;(globalThis as any).useCookie = (name: string, _opts?: any) => {
  return createMockCookie(name)
}

;(globalThis as any).useRuntimeConfig = () => ({
  public: {
    apiBase: '/api/v1',
    wsBase: '/api/v1/collaboration/ws',
    appName: 'Invostar',
    appVersion: '1.0.0',
  },
  apiProxyTarget: 'http://localhost:8080',
})

;(globalThis as any).useRoute = () => ({
  path: '/',
  fullPath: '/',
  query: {},
  params: {},
})

;(globalThis as any).navigateTo = vi.fn().mockResolvedValue(true)

;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
  success: true,
  data: {},
})
