import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { useApi } from '~/composables/useApi'
import type { Assignee, Ticket, TicketComment } from '~/utils/supportTypes'

export const useTicketsStore = defineStore('tickets', () => {
  const api = useApi()

  const tickets = ref<Ticket[]>([])
  const kpiTickets = ref<Ticket[]>([])
  const assignees = ref<Assignee[]>([])
  const commentsMap = ref<Record<string, TicketComment[]>>({})
  const loading = ref(false)

  const openCount = computed(() =>
    kpiTickets.value.filter(t => t.status !== 'closed' && t.status !== 'resolved').length,
  )
  const urgentCount = computed(() =>
    kpiTickets.value.filter(t => t.priority === 'urgent' && t.status !== 'closed' && t.status !== 'resolved').length,
  )

  async function fetchTickets(params?: Record<string, string>) {
    loading.value = true
    try {
      const qs = params ? new URLSearchParams(params).toString() : ''
      const res = await api.get<Ticket[]>(qs ? `/support/tickets?${qs}` : '/support/tickets')
      if (res.success && Array.isArray(res.data)) {
        tickets.value = res.data
        if (!qs) kpiTickets.value = res.data
      }
    } finally {
      loading.value = false
    }
  }

  async function fetchKpiTickets() {
    const res = await api.get<Ticket[]>('/support/tickets')
    if (res.success && Array.isArray(res.data)) {
      kpiTickets.value = res.data
    }
  }

  async function fetchAssignees() {
    const res = await api.get<Assignee[]>('/support/assignees')
    if (res.success && Array.isArray(res.data)) {
      assignees.value = res.data
    }
  }

  async function fetchTicketDetail(id: string) {
    const res = await api.get<Ticket & { comments?: TicketComment[] }>(`/support/tickets/${id}`)
    if (res.success && res.data?.comments) {
      commentsMap.value[id] = res.data.comments
    }
    return res
  }

  function applyStatusEvent(payload: { id?: string; status?: string }) {
    if (!payload?.id || !payload?.status) return
    const idx = tickets.value.findIndex(t => t.id === payload.id)
    if (idx !== -1) tickets.value[idx].status = payload.status
    const kIdx = kpiTickets.value.findIndex(t => t.id === payload.id)
    if (kIdx !== -1) kpiTickets.value[kIdx].status = payload.status
  }

  // Live ticket status changes pushed by the server.
  let socket: WebSocket | null = null
  let shouldReconnect = false

  function handleWSEvent(raw: string) {
    try {
      const ev = JSON.parse(raw) as { type: string, payload?: { id?: string, status?: string } }
      if (ev.type === 'ticket:status:changed' && ev.payload) applyStatusEvent(ev.payload)
    } catch {
      // Ignore malformed WebSocket frames.
    }
  }

  function connectWS(token: string) {
    if (typeof window === 'undefined' || !token) return
    shouldReconnect = true
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) return
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${proto}//${window.location.host}/api/v1/support/ws?token=${encodeURIComponent(token)}`)
    socket = ws
    ws.onmessage = msg => handleWSEvent(String(msg.data))
    ws.onclose = () => {
      // A socket closed by disconnectWS may report late, after a newer one has opened.
      if (socket !== ws) return
      socket = null
      if (shouldReconnect) {
        setTimeout(() => {
          if (shouldReconnect) connectWS(token)
        }, 5000)
      }
    }
  }

  function disconnectWS() {
    shouldReconnect = false
    socket?.close()
    socket = null
  }

  return {
    handleWSEvent,
    connectWS,
    disconnectWS,
    tickets,
    kpiTickets,
    assignees,
    commentsMap,
    loading,
    openCount,
    urgentCount,
    fetchTickets,
    fetchKpiTickets,
    fetchAssignees,
    fetchTicketDetail,
    applyStatusEvent,
  }
})
