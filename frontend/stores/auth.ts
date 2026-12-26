import { defineStore } from 'pinia'
import { useBrandingStore } from './branding'
import { computed, ref } from 'vue'

export interface UserProfile {
  id: string
  organization_id: string
  branch_id?: string
  email: string
  full_name: string
  is_superadmin: boolean
  roles: string[]
  permissions: string[]
}

export interface AuthTokens {
  access_token: string
  refresh_token: string
  expires_at: string
}

export interface BranchInfo {
  id: string
  name: string
  code: string
  is_active?: boolean
}

export const useAuthStore = defineStore('auth', () => {
  const tokenCookie = useCookie<string | null>('invostar_access_token', {
    maxAge: 60 * 60 * 24 * 7, // 7 days
    sameSite: 'lax',
    path: '/',
  })
  const refreshTokenCookie = useCookie<string | null>('invostar_refresh_token', {
    maxAge: 60 * 60 * 24 * 30, // 30 days
    sameSite: 'lax',
    path: '/',
  })
  const expiresAtCookie = useCookie<string | null>('invostar_expires_at', {
    maxAge: 60 * 60 * 24 * 30, // 30 days
    sameSite: 'lax',
    path: '/',
  })
  const userCookie = useCookie<UserProfile | null>('invostar_user_profile', {
    maxAge: 60 * 60 * 24 * 7,
    sameSite: 'lax',
    path: '/',
  })
  const orgNameCookie = useCookie<string | null>('invostar_org_name', {
    maxAge: 60 * 60 * 24 * 7,
    sameSite: 'lax',
    path: '/',
  })
  const branchCookie = useCookie<BranchInfo | null>('invostar_active_branch', {
    maxAge: 60 * 60 * 24 * 7,
    sameSite: 'lax',
    path: '/',
  })

  const tokens = ref<AuthTokens | null>(
    tokenCookie.value || refreshTokenCookie.value
      ? {
          access_token: tokenCookie.value || '',
          refresh_token: refreshTokenCookie.value || '',
          expires_at: expiresAtCookie.value || '',
        }
      : null
  )

  const user = ref<UserProfile | null>(userCookie.value || null)
  const organizationName = ref<string>(orgNameCookie.value || 'Invostar Retail Group')
  const activeBranch = ref<BranchInfo | null>(branchCookie.value || null)
  const branches = ref<BranchInfo[]>([])
  const isHydrated = ref<boolean>(false)
  let hydratePromise: Promise<void> | null = null

  const isAuthenticated = computed(() => !!tokens.value?.access_token || !!tokens.value?.refresh_token || !!refreshTokenCookie.value)
  const isSuperadmin = computed(() => !!user.value?.is_superadmin)
  const permissions = computed(() => user.value?.permissions || [])
  const roles = computed(() => user.value?.roles || [])
  const branchName = computed(() => activeBranch.value?.name || branches.value[0]?.name || 'Select Branch')

  function resolveApiBase(): string {
    const config = useRuntimeConfig()
    let baseURL = config.public.apiBase || '/api/v1'
    if (import.meta.server && !baseURL.startsWith('http://') && !baseURL.startsWith('https://')) {
      const target = String(config.apiProxyTarget || 'http://localhost:8080').replace(/\/+$/, '')
      baseURL = target + (baseURL.startsWith('/') ? baseURL : '/' + baseURL)
    }
    return baseURL
  }

  let silentRefreshTimer: any = null

  function startSilentRefreshTimer() {
    if (import.meta.server) return
    if (silentRefreshTimer) {
      clearTimeout(silentRefreshTimer)
      silentRefreshTimer = null
    }

    const currentRefreshToken = tokens.value?.refresh_token || refreshTokenCookie.value
    if (!currentRefreshToken) return

    let delayMs = 12 * 60 * 1000 // default 12 minutes
    const expiresAtStr = tokens.value?.expires_at || expiresAtCookie.value
    if (expiresAtStr) {
      const expiry = new Date(expiresAtStr).getTime()
      const now = Date.now()
      const remaining = expiry - now
      if (remaining > 120000) {
        delayMs = remaining - 120000 // refresh 2 minutes prior
      } else if (remaining > 10000) {
        delayMs = Math.max(5000, remaining - 10000)
      } else {
        delayMs = 2000
      }
    }

    silentRefreshTimer = setTimeout(async () => {
      await refreshTokens()
    }, delayMs)
  }

  function setAuth(newUser: UserProfile, newTokens: AuthTokens, orgName?: string) {
    user.value = newUser
    tokens.value = newTokens
    tokenCookie.value = newTokens.access_token
    refreshTokenCookie.value = newTokens.refresh_token
    expiresAtCookie.value = newTokens.expires_at || ''
    userCookie.value = newUser
    isHydrated.value = false

    if (orgName) {
      organizationName.value = orgName
      orgNameCookie.value = orgName
    }

    startSilentRefreshTimer()
  }

  function setTokens(newTokens: AuthTokens) {
    tokens.value = newTokens
    tokenCookie.value = newTokens.access_token
    refreshTokenCookie.value = newTokens.refresh_token
    expiresAtCookie.value = newTokens.expires_at || ''
    startSilentRefreshTimer()
  }

  let refreshPromise: Promise<boolean> | null = null

  async function refreshTokens(): Promise<boolean> {
    const rf = tokens.value?.refresh_token || refreshTokenCookie.value
    if (!rf) {
      return false
    }

    if (refreshPromise) {
      return refreshPromise
    }

    refreshPromise = (async () => {
      try {
        const baseURL = resolveApiBase()
        const headers: Record<string, string> = {
          'Content-Type': 'application/json',
        }
        if (activeBranch.value?.id) {
          headers['X-Branch-ID'] = activeBranch.value.id
        }

        const res = await $fetch<{
          success: boolean
          data?: {
            tokens: AuthTokens
            user?: UserProfile
            organization?: { name: string; code: string }
          }
        }>('/auth/refresh', {
          baseURL,
          method: 'POST',
          headers,
          body: {
            refresh_token: rf,
          },
        })

        if (res?.success && res.data?.tokens?.access_token) {
          setTokens(res.data.tokens)

          if (res.data.user) {
            user.value = { ...user.value, ...res.data.user }
            userCookie.value = user.value
          }
          if (res.data.organization?.name) {
            organizationName.value = res.data.organization.name
            orgNameCookie.value = res.data.organization.name
          }
          return true
        }

        return false
      } catch (err: any) {
        // The server refusing the refresh token means the session is over: drop it, so the route
        // guard sends the user to the login page. A network or server failure says nothing about the
        // session (the POS must keep working offline), so the stored session is kept.
        const status = err?.response?.status ?? err?.statusCode
        if (status === 400 || status === 401 || status === 403) {
          clearAuth()
        }
        return false
      } finally {
        refreshPromise = null
      }
    })()

    return refreshPromise
  }

  // Auto-refresh when returning to tab or window focus
  if (typeof window !== 'undefined') {
    const checkAndRefreshIfNeeded = async () => {
      const rf = tokens.value?.refresh_token || refreshTokenCookie.value
      if (!rf) return
      if (!tokens.value?.access_token || !tokenCookie.value) {
        await refreshTokens()
        return
      }
      const expiresAtStr = tokens.value?.expires_at || expiresAtCookie.value
      if (expiresAtStr) {
        const expiry = new Date(expiresAtStr).getTime()
        if (Date.now() + 120000 >= expiry) {
          await refreshTokens()
        }
      }
    }

    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible') {
        checkAndRefreshIfNeeded()
      }
    })

    window.addEventListener('focus', () => {
      checkAndRefreshIfNeeded()
    })

    if (tokens.value?.refresh_token || refreshTokenCookie.value) {
      startSilentRefreshTimer()
    }
  }

  function updateUser(updated: Partial<UserProfile>) {
    if (user.value) {
      user.value = { ...user.value, ...updated }
      userCookie.value = user.value
    }
  }

  function setActiveBranch(branch: BranchInfo | null) {
    activeBranch.value = branch
    branchCookie.value = branch
  }

  function setBranches(list: BranchInfo[]) {
    const activeOnly = (list || []).filter((b) => b && b.is_active !== false)
    branches.value = activeOnly

    if (activeOnly.length === 0) {
      return
    }

    const currentID = activeBranch.value?.id
    const matched = currentID ? activeOnly.find((b) => b.id === currentID) : undefined
    if (matched) {
      activeBranch.value = matched
      branchCookie.value = matched
    } else {
      activeBranch.value = activeOnly[0]
      branchCookie.value = activeOnly[0]
    }
  }

  function clearAuth() {
    if (silentRefreshTimer) {
      clearTimeout(silentRefreshTimer)
      silentRefreshTimer = null
    }

    user.value = null
    tokens.value = null
    activeBranch.value = null
    branches.value = []
    organizationName.value = 'Invostar Retail Group'
    isHydrated.value = false
    hydratePromise = null

    tokenCookie.value = null
    refreshTokenCookie.value = null
    expiresAtCookie.value = null
    userCookie.value = null
    orgNameCookie.value = null
    branchCookie.value = null
  }

  function logout() {
    clearAuth()
    useBrandingStore().reset() // the next sign-in may be another organization
    navigateTo('/login')
  }

  async function refreshBranches() {
    if (!tokens.value?.access_token) return
    try {
      const baseURL = resolveApiBase()
      const headers: Record<string, string> = {
        Authorization: `Bearer ${tokens.value.access_token}`,
      }
      if (activeBranch.value?.id) {
        headers['X-Branch-ID'] = activeBranch.value.id
      }
      const res = await $fetch<{ success: boolean; data?: BranchInfo[] }>('/settings/branches', {
        baseURL,
        headers,
      })
      if (res?.success && Array.isArray(res.data)) {
        setBranches(res.data)
      }
    } catch {
      // Non-fatal; hydrateSession handles 401
    }
  }

  async function hydrateSession(force = false) {
    if (!tokens.value?.access_token) return
    if (isHydrated.value && !force) return
    if (hydratePromise && !force) return hydratePromise

    hydratePromise = (async () => {
      const baseURL = resolveApiBase()
      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${tokens.value!.access_token}`,
      }
      if (activeBranch.value?.id) {
        headers['X-Branch-ID'] = activeBranch.value.id
      }

      try {
        const [meRes, brRes] = await Promise.all([
          $fetch<{ success: boolean; data?: any }>('/auth/me', { baseURL, headers }),
          $fetch<{ success: boolean; data?: BranchInfo[] }>('/settings/branches', { baseURL, headers }).catch(() => null),
        ])

        if (meRes?.success && meRes.data) {
          const d = meRes.data
          user.value = {
            id: d.user_id || user.value?.id || '',
            organization_id: d.organization_id || user.value?.organization_id || '',
            branch_id: d.branch_id || d.branch?.id || user.value?.branch_id,
            email: d.email || user.value?.email || '',
            full_name: d.full_name || user.value?.full_name || '',
            is_superadmin: !!d.is_superadmin,
            roles: d.roles || [],
            permissions: d.permissions || [],
          }
          userCookie.value = user.value

          if (d.organization?.name) {
            organizationName.value = d.organization.name
            orgNameCookie.value = d.organization.name
          }

          if (d.branch?.id && !activeBranch.value?.id) {
            setActiveBranch({
              id: d.branch.id,
              name: d.branch.name,
              code: d.branch.code,
              is_active: true,
            })
          }
        }

        if (brRes?.success && Array.isArray(brRes.data)) {
          setBranches(brRes.data)
        }

        isHydrated.value = true
      } catch (err: any) {
        const status = err?.response?.status ?? err?.statusCode
        if (status === 401) {
          if (tokens.value?.refresh_token) {
            const refreshed = await refreshTokens()
            if (refreshed) {
              return hydrateSession(true)
            }
          }
          clearAuth()
          if (import.meta.client) {
            const route = useRoute()
            if (!route.path.startsWith('/login')) {
              await navigateTo({ path: '/login', query: { redirect: route.fullPath } })
            }
          }
        }
      } finally {
        hydratePromise = null
      }
    })()

    return hydratePromise
  }

  return {
    user,
    tokens,
    activeBranch,
    branches,
    organizationName,
    branchName,
    isAuthenticated,
    isHydrated,
    isSuperadmin,
    permissions,
    roles,
    setAuth,
    setTokens,
    refreshTokens,
    updateUser,
    clearAuth,
    logout,
    setActiveBranch,
    setBranches,
    refreshBranches,
    hydrateSession,
  }
})
