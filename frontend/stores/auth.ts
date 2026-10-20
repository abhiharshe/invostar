import { defineStore } from 'pinia'
import { computed } from 'vue'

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
    tokenCookie.value
      ? {
          access_token: tokenCookie.value,
          refresh_token: refreshTokenCookie.value || '',
          expires_at: '',
        }
      : null
  )

  const user = ref<UserProfile | null>(userCookie.value || null)
  const organizationName = ref<string>(orgNameCookie.value || 'Invostar Retail Group')
  const activeBranch = ref<BranchInfo | null>(
    branchCookie.value || {
      id: 'b1000000-0000-0000-0000-000000000001',
      name: 'Downtown Flagship Store',
      code: 'BR-DT01',
    }
  )

  const isAuthenticated = computed(() => !!tokens.value?.access_token)
  const isSuperadmin = computed(() => !!user.value?.is_superadmin)
  const permissions = computed(() => user.value?.permissions || [])
  const roles = computed(() => user.value?.roles || [])
  const branchName = computed(() => activeBranch.value?.name || 'Main Downtown Store')

  function setAuth(newUser: UserProfile, newTokens: AuthTokens, orgName?: string) {
    user.value = newUser
    tokens.value = newTokens
    tokenCookie.value = newTokens.access_token
    refreshTokenCookie.value = newTokens.refresh_token
    userCookie.value = newUser

    if (orgName) {
      organizationName.value = orgName
      orgNameCookie.value = orgName
    }
  }

  function updateUser(updated: Partial<UserProfile>) {
    if (user.value) {
      user.value = { ...user.value, ...updated }
      userCookie.value = user.value
    }
  }

  function clearAuth() {
    user.value = null
    tokens.value = null
    tokenCookie.value = null
    refreshTokenCookie.value = null
    userCookie.value = null
  }

  function logout() {
    clearAuth()
    navigateTo('/login')
  }

  function setActiveBranch(branch: BranchInfo) {
    activeBranch.value = branch
    branchCookie.value = branch
  }

  return {
    user,
    tokens,
    activeBranch,
    organizationName,
    branchName,
    isAuthenticated,
    isSuperadmin,
    permissions,
    roles,
    setAuth,
    updateUser,
    clearAuth,
    logout,
    setActiveBranch,
  }
})
