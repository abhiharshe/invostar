// Plumbing shared by the POS stores. They call the API with the global $fetch so they run in tests.
import { useAuthStore } from '../stores/auth'

export interface ApiEnvelope<T> {
  success: boolean
  data?: T
}

export interface ApiFailure {
  status?: number
  code?: string
  message: string
}

export function newUuid(): string {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return globalThis.crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = Math.floor(Math.random() * 16)
    return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16)
  })
}

export function authHeaders(): Record<string, string> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  try {
    const authStore = useAuthStore()
    if (authStore.tokens?.access_token) {
      headers['Authorization'] = `Bearer ${authStore.tokens.access_token}`
    }
    if (authStore.activeBranch?.id) {
      headers['X-Branch-ID'] = authStore.activeBranch.id
    }
  } catch {
    // Auth store unavailable (standalone / test context)
  }
  return headers
}

/** A failure with no HTTP status is a network failure; anything with a status is a server answer. */
export function failureOf(err: unknown): ApiFailure {
  const e = err as {
    statusCode?: number
    status?: number
    message?: string
    data?: { error?: { code?: string; message?: string } }
    response?: { status?: number; _data?: { error?: { code?: string; message?: string } } }
  }
  const body = e?.response?._data?.error ?? e?.data?.error
  return {
    status: e?.response?.status ?? e?.statusCode ?? e?.status,
    code: body?.code,
    message: body?.message ?? e?.message ?? 'Request failed',
  }
}
