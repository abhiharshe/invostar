import { defineEventHandler, proxyRequest } from 'h3'

export default defineEventHandler((event) => {
  const config = useRuntimeConfig(event)
  const targetBase = String(config.apiProxyTarget || 'http://localhost:8080').replace(/\/+$/, '')
  return proxyRequest(event, `${targetBase}${event.path}`)
})
