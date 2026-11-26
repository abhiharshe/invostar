import { vi } from 'vitest'
import { ref } from 'vue'

export const navigateTo = vi.fn().mockResolvedValue(true)
export const defineNuxtRouteMiddleware = (fn: any) => fn
export const useRoute = () => ({
  path: '/',
  fullPath: '/',
  query: {},
  params: {},
})
export const useRuntimeConfig = () => ({
  public: {
    apiBase: '/api/v1',
    wsBase: '/api/v1/collaboration/ws',
    appName: 'Invostar',
    appVersion: '1.0.0',
  },
  apiProxyTarget: 'http://localhost:8080',
})
