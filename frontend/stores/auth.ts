import { defineStore } from 'pinia'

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
  const user = ref<UserProfile | null>(null)
  const tokens = ref<AuthTokens | null>(null)
  const activeBranch = ref<BranchInfo | null>({
    id: 'b1000000-0000-0000-0000-000000000001',
    name: 'Downtown Flagship Store',
    code: 'BR-DT01',
  })

  const isAuthenticated = computed(() => !!tokens.value?.access_token)
  const isSuperadmin = computed(() => !!user.value?.is_superadmin)
  const permissions = computed(() => user.value?.permissions || [])
  const roles = computed(() => user.value?.roles || [])

  const organizationName = ref<string>('Invostar Retail Group')
  const branchName = computed(() => activeBranch.value?.name || 'Main Downtown Store')

  function setAuth(newUser: UserProfile, newTokens: AuthTokens, orgName?: string) {
    user.value = newUser
    tokens.value = newTokens
    if (orgName) {
      organizationName.value = orgName
    }
  }

  function clearAuth() {
    user.value = null
    tokens.value = null
  }

  function logout() {
    clearAuth()
  }

  function setActiveBranch(branch: BranchInfo) {
    activeBranch.value = branch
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
    clearAuth,
    logout,
    setActiveBranch,
  }
})

