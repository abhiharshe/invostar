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
    options: Parameters<typeof $fetch>[1] = {}
  ): Promise<ApiResponse<T>> {
    let baseURL = config.public.apiBase || '/api/v1'
    if (import.meta.server && !baseURL.startsWith('http://') && !baseURL.startsWith('https://')) {
      baseURL = 'http://backend:8080' + (baseURL.startsWith('/') ? baseURL : '/' + baseURL)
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
      const status = err.response?.status
      if (status === 401) {
        authStore.clearAuth()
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

