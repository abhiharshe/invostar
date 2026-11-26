import { computed } from 'vue'
import { useAuthStore } from '~/stores/auth'

export function usePermissions() {
  const authStore = useAuthStore()

  /**
   * Evaluates if the current user possesses the given permission code.
   * Supports exact match, domain wildcards (`pos:*`), and global wildcard (`*` or `*:*:*`).
   */
  function can(permission?: string | string[]): boolean {
    if (!permission || (Array.isArray(permission) && permission.length === 0)) {
      return true
    }

    if (authStore.isSuperadmin) {
      return true
    }

    const held = authStore.permissions
    if (!held || held.length === 0) {
      return false
    }

    const checkSingle = (req: string): boolean => {
      if (!req) return true
      const reqParts = req.split(':')
      for (const p of held) {
        if (p === '*' || p === '*:*:*' || p === req) {
          return true
        }

        const parts = p.split(':')
        if (parts.length === 2 && parts[1] === '*') {
          if (reqParts.length >= 1 && reqParts[0] === parts[0]) {
            return true
          }
        }
        if (parts.length === 3) {
          const match0 = parts[0] === '*' || (reqParts.length >= 1 && parts[0] === reqParts[0])
          const match1 = parts[1] === '*' || (reqParts.length >= 2 && parts[1] === reqParts[1])
          const match2 = parts[2] === '*' || (reqParts.length >= 3 && parts[2] === reqParts[2])
          if (match0 && match1 && match2) {
            return true
          }
        }
      }
      return false
    }

    if (Array.isArray(permission)) {
      return permission.every((p) => checkSingle(p))
    }

    return checkSingle(permission)
  }

  /**
   * Evaluates whether the current user possesses at least one permission from the list.
   */
  function canAny(permissions?: string[]): boolean {
    if (!permissions || permissions.length === 0) {
      return true
    }
    if (authStore.isSuperadmin) {
      return true
    }
    return permissions.some((p) => can(p))
  }

  function hasRole(roleName: string): boolean {
    if (authStore.isSuperadmin) return true
    return authStore.roles.includes(roleName)
  }

  return {
    can,
    canAny,
    hasRole,
    isSuperadmin: computed(() => authStore.isSuperadmin),
    permissions: computed(() => authStore.permissions),
    roles: computed(() => authStore.roles),
  }
}
