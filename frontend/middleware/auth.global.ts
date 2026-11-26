import { defineNuxtRouteMiddleware, navigateTo } from '#app'
import { useAuthStore } from '~/stores/auth'

export default defineNuxtRouteMiddleware(async (to) => {
  const authStore = useAuthStore()
  const publicRoutes = ['/login', '/forgot-password', '/reset-password', '/onboarding']

  const isPublicRoute = publicRoutes.some((route) => to.path === route || to.path.startsWith(`${route}/`))

  const tokenCookie = useCookie<string | null>('invostar_access_token')
  const refreshTokenCookie = useCookie<string | null>('invostar_refresh_token')

  // If access token is missing or expired, but a refresh token is present, attempt silent refresh before routing
  if ((!authStore.tokens?.access_token || !tokenCookie.value) && (authStore.tokens?.refresh_token || refreshTokenCookie.value)) {
    await authStore.refreshTokens()
  }

  const isAuthenticated = authStore.isAuthenticated || !!tokenCookie.value || !!refreshTokenCookie.value

  // If user is not authenticated and trying to access a protected route
  if (!isAuthenticated && !isPublicRoute) {
    return navigateTo({
      path: '/login',
      query: { redirect: to.fullPath },
    })
  }

  // If user is already authenticated and trying to access login/auth pages
  if (isAuthenticated && isPublicRoute && to.path !== '/onboarding') {
    return navigateTo('/')
  }
})
