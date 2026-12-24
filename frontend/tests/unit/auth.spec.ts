import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useAuthStore } from '~/stores/auth'

describe('useAuthStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('initializes with null credentials when cookies are absent', () => {
    const auth = useAuthStore()
    expect(auth.user).toBeNull()
    expect(auth.tokens).toBeNull()
    expect(auth.isAuthenticated).toBe(false)
  })

  it('sets user, tokens, and active branch properly upon login', () => {
    const auth = useAuthStore()

    const mockUser = {
      id: 'u1001',
      organization_id: 'org1001',
      email: 'cashier@invostar.io',
      full_name: 'Jordan Smith',
      is_superadmin: false,
      roles: ['Cashier'],
      permissions: ['pos:checkout:create', 'catalog:product:read'],
    }

    const mockTokens = {
      access_token: 'valid.access.jwt',
      refresh_token: 'valid.refresh.jwt',
      expires_at: new Date(Date.now() + 15 * 60 * 1000).toISOString(),
    }

    auth.setAuth(mockUser, mockTokens, 'Acme Retail Ltd')

    expect(auth.user?.full_name).toBe('Jordan Smith')
    expect(auth.tokens?.access_token).toBe('valid.access.jwt')
    expect(auth.organizationName).toBe('Acme Retail Ltd')
    expect(auth.isAuthenticated).toBe(true)
    expect(auth.roles).toContain('Cashier')
    expect(auth.permissions).toContain('pos:checkout:create')
  })

  it('performs silent token refresh successfully and updates state', async () => {
    const auth = useAuthStore()

    auth.setAuth(
      {
        id: 'u1001',
        organization_id: 'org1001',
        email: 'test@invostar.io',
        full_name: 'Test User',
        is_superadmin: false,
        roles: [],
        permissions: [],
      },
      {
        access_token: 'old.access.jwt',
        refresh_token: 'current.refresh.jwt',
        expires_at: new Date(Date.now() + 1000).toISOString(),
      }
    )

    const newTokens = {
      access_token: 'new.access.jwt',
      refresh_token: 'new.refresh.jwt',
      expires_at: new Date(Date.now() + 15 * 60 * 1000).toISOString(),
    }

    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: {
        tokens: newTokens,
        user: { full_name: 'Test User (Refreshed)' },
      },
    })

    const success = await auth.refreshTokens()
    expect(success).toBe(true)
    expect(auth.tokens?.access_token).toBe('new.access.jwt')
    expect(auth.tokens?.refresh_token).toBe('new.refresh.jwt')
    expect(auth.user?.full_name).toBe('Test User (Refreshed)')
  })

  it('ends the session when the server rejects the refresh token', async () => {
    const auth = useAuthStore()
    auth.setAuth(
      { id: 'u1', organization_id: 'o1', email: 'a@b.c', full_name: 'A', is_superadmin: true, roles: [], permissions: [] },
      { access_token: '', refresh_token: 'revoked.refresh.jwt', expires_at: '' },
    )
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue({ response: { status: 401 } })

    expect(await auth.refreshTokens()).toBe(false)
    expect(auth.isAuthenticated).toBe(false)
    expect(auth.user).toBeNull()
  })

  it('keeps the session when the refresh fails only because the network is down', async () => {
    const auth = useAuthStore()
    auth.setAuth(
      { id: 'u1', organization_id: 'o1', email: 'a@b.c', full_name: 'A', is_superadmin: true, roles: [], permissions: [] },
      { access_token: '', refresh_token: 'good.refresh.jwt', expires_at: '' },
    )
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(new Error('fetch failed'))

    expect(await auth.refreshTokens()).toBe(false)
    expect(auth.isAuthenticated).toBe(true)
    expect(auth.user).not.toBeNull()
  })

  it('hydrates user session and permissions from /auth/me', async () => {
    const auth = useAuthStore()

    auth.setTokens({
      access_token: 'token.abc',
      refresh_token: 'refresh.abc',
      expires_at: '',
    })

    ;(globalThis as any).$fetch = vi.fn().mockImplementation((url: string) => {
      if (url.includes('/auth/me')) {
        return Promise.resolve({
          success: true,
          data: {
            user_id: 'u-1234',
            organization_id: 'org-1234',
            email: 'admin@invostar.io',
            full_name: 'Admin User',
            is_superadmin: true,
            roles: ['SuperAdmin'],
            permissions: ['*:*:*'],
            organization: { name: 'Invostar HQ' },
          },
        })
      }
      if (url.includes('/settings/branches')) {
        return Promise.resolve({
          success: true,
          data: [
            { id: 'b1', name: 'Downtown Branch', code: 'BR-01', is_active: true },
          ],
        })
      }
      return Promise.reject(new Error('Unknown url'))
    })

    await auth.hydrateSession(true)

    expect(auth.isHydrated).toBe(true)
    expect(auth.user?.full_name).toBe('Admin User')
    expect(auth.isSuperadmin).toBe(true)
    expect(auth.branches).toHaveLength(1)
    expect(auth.organizationName).toBe('Invostar HQ')
  })

  it('clears credentials completely on clearAuth', () => {
    const auth = useAuthStore()

    auth.setAuth(
      {
        id: 'u1',
        organization_id: 'o1',
        email: 'a@b.com',
        full_name: 'User',
        is_superadmin: false,
        roles: [],
        permissions: [],
      },
      {
        access_token: 'tok',
        refresh_token: 'ref',
        expires_at: '',
      }
    )

    auth.clearAuth()

    expect(auth.user).toBeNull()
    expect(auth.tokens).toBeNull()
    expect(auth.isAuthenticated).toBe(false)
  })
})
