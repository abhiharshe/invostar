import tailwindcss from '@tailwindcss/vite'

// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2024-11-01',
  devtools: { enabled: true },

  modules: [
    '@pinia/nuxt',
    '@nuxtjs/color-mode',
  ],

  components: [
    {
      path: '~/components/common',
      pathPrefix: false,
    },
    '~/components',
  ],

  colorMode: {
    classSuffix: '', // Applies 'dark' class directly without suffix
    preference: 'system',
    fallback: 'light',
    storageKey: 'invostar-color-mode',
  },

  css: [
    '~/assets/css/main.css',
    'remixicon/fonts/remixicon.css',
  ],

  vite: {
    plugins: [
      tailwindcss(),
    ],
  },

  // Needed by server/api/v1/support/ws.ts.
  nitro: {
    experimental: { websocket: true },
  },

  runtimeConfig: {
    apiProxyTarget: process.env.NUXT_API_PROXY_TARGET || 'http://localhost:8080',
    public: {
      apiBase: process.env.NUXT_PUBLIC_API_BASE || '/api/v1',
      wsBase: process.env.NUXT_PUBLIC_WS_BASE || '/api/v1/collaboration/ws',
      appName: 'Invostar',
      appVersion: '1.0.0',
    },
  },

  app: {
    head: {
      title: 'Invostar — ERP & High-Speed POS',
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        { name: 'description', content: 'High-Performance Modular ERP & High-Speed Retail POS' },
      ],
      link: [
        { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' },
      ],
    },
  },
})

