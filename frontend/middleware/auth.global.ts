import { defineNuxtRouteMiddleware, navigateTo } from '#app'
import { useAuthStore } from '~/stores/auth'

export default defineNuxtRouteMiddleware((to) => {
  const authStore = useAuthStore()
  const publicRoutes = ['/login', '/forgot-password', '/reset-password', '/onboarding']

  const isPublicRoute = publicRoutes.some((route) => to.path === route || to.path.startsWith(`${route}/`))

  const tokenCookie = useCookie('invostar_access_token')
  const isAuthenticated = authStore.isAuthenticated || !!tokenCookie.value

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
