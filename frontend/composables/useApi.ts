import { useAuthStore } from '~/stores/auth'

export interface ApiResponse<T = any> {
  success: boolean
  data?: T
  meta?: {
    page: number
    per_page: number
    total: number
    total_pages: number
  }
  error?: {
    code: string
    message: string
    details?: any
  }
}

export function useApi() {
  const config = useRuntimeConfig()
  const authStore = useAuthStore()

  async function request<T>(
    endpoint: string,
    options: Parameters<typeof $fetch>[1] = {},
    isRetry = false
  ): Promise<ApiResponse<T>> {
    let baseURL = config.public.apiBase || '/api/v1'
    if (import.meta.server && !baseURL.startsWith('http://') && !baseURL.startsWith('https://')) {
      const target = String(config.apiProxyTarget || 'http://localhost:8080').replace(/\/+$/, '')
      baseURL = target + (baseURL.startsWith('/') ? baseURL : '/' + baseURL)
    }

    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string> || {}),
    }

    if (authStore.tokens?.access_token) {
      headers['Authorization'] = `Bearer ${authStore.tokens.access_token}`
    }

    if (authStore.activeBranch?.id) {
      headers['X-Branch-ID'] = authStore.activeBranch.id
    }

    try {
      const response = await $fetch<ApiResponse<T>>(endpoint, {
        baseURL,
        headers,
        ...options,
      })
      return response
    } catch (err: any) {
      const status = err.response?.status ?? err.statusCode
      const isAuthEndpoint =
        endpoint.includes('/auth/login') ||
        endpoint.includes('/auth/refresh') ||
        endpoint.includes('/auth/reset-password') ||
        endpoint.includes('/auth/forgot-password')

      if (status === 401 && !isAuthEndpoint) {
        const rfToken = authStore.tokens?.refresh_token || useCookie<string | null>('invostar_refresh_token').value
        if (!isRetry && rfToken) {
          const refreshed = await authStore.refreshTokens()
          if (refreshed) {
            const retryOptions = { ...options }
            if (authStore.tokens?.access_token) {
              retryOptions.headers = {
                ...(retryOptions.headers as Record<string, string> || {}),
                Authorization: `Bearer ${authStore.tokens.access_token}`,
              }
            }
            return request<T>(endpoint, retryOptions, true)
          }
        }

        authStore.clearAuth()
        if (import.meta.client) {
          const route = useRoute()
          if (!route.path.startsWith('/login')) {
            await navigateTo({ path: '/login', query: { redirect: route.fullPath } })
          }
        }
      }

      return {
        success: false,
        error: {
          code: err.response?._data?.error?.code || 'NETWORK_ERROR',
          message: err.response?._data?.error?.message || err.message || 'Request failed',
          details: err.response?._data?.error?.details,
        },
      }
    }
  }

  return {
    get: <T>(url: string, opts?: any) => request<T>(url, { method: 'GET', ...opts }),
    post: <T>(url: string, body?: any, opts?: any) => request<T>(url, { method: 'POST', body, ...opts }),
    put: <T>(url: string, body?: any, opts?: any) => request<T>(url, { method: 'PUT', body, ...opts }),
    patch: <T>(url: string, body?: any, opts?: any) => request<T>(url, { method: 'PATCH', body, ...opts }),
    delete: <T>(url: string, opts?: any) => request<T>(url, { method: 'DELETE', ...opts }),
  }
}

