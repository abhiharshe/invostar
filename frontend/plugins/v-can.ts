import { usePermissions } from '~/composables/usePermissions'

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.directive('can', {
    mounted(el, binding) {
      const { can } = usePermissions()
      const value = binding.value

      if (!value) return

      const allowed = can(value)
      if (!allowed) {
        el.parentNode?.removeChild(el)
      }
    },
    updated(el, binding) {
      const { can } = usePermissions()
      const value = binding.value

      if (!value) return

      const allowed = can(value)
      if (!allowed) {
        el.parentNode?.removeChild(el)
      }
    },
  })
})

