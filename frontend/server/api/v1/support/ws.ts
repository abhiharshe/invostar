// The catch-all /api proxy is plain HTTP and cannot upgrade a connection, so the support desk's
// ticket-status WebSocket is relayed to the backend here.
type Relay = { socket: WebSocket; queue: string[] }

const relays = new Map<string, Relay>()

export default defineWebSocketHandler({
  open(peer) {
    const base = String(useRuntimeConfig().apiProxyTarget || 'http://localhost:8080').replace(/\/+$/, '')
    const { pathname, search } = new URL(peer.request?.url || '/', 'http://localhost')
    const socket = new WebSocket(`${base.replace(/^http/, 'ws')}${pathname}${search}`)
    const relay: Relay = { socket, queue: [] }
    relays.set(peer.id, relay)

    socket.onopen = () => relay.queue.splice(0).forEach((m) => socket.send(m))
    socket.onmessage = (event) => peer.send(String(event.data))
    socket.onerror = () => peer.close()
    socket.onclose = () => peer.close()
  },
  message(peer, message) {
    const relay = relays.get(peer.id)
    if (!relay) return
    if (relay.socket.readyState === WebSocket.OPEN) relay.socket.send(message.text())
    else relay.queue.push(message.text())
  },
  close(peer) {
    relays.get(peer.id)?.socket.close()
    relays.delete(peer.id)
  },
})
