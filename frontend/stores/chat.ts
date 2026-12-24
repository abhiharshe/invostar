import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { useApi } from '~/composables/useApi'
import { useTicketsStore } from './tickets'

export interface ChatAttachment {
  name: string
  url: string
  mime_type?: string
  size_bytes?: number
}

export interface ChatChannel {
  id: string
  branch_id?: string
  name: string
  channel_type: string
  reference_type?: string
  reference_id?: string
  is_private?: boolean
  unread_count: number
}

export interface ChatMessage {
  id: string
  channel_id: string
  sender_id?: string
  sender_name: string
  sender_role: string
  message_text: string
  attachments?: ChatAttachment[]
  created_at: string
}

export const useChatStore = defineStore('chat', () => {
  const api = useApi()

  const channels = ref<ChatChannel[]>([])
  const messagesMap = ref<Record<string, ChatMessage[]>>({})
  const selectedChannelId = ref<string | null>(null)
  const typingUsers = ref<Record<string, string[]>>({})
  const onlineUsers = ref<Record<string, boolean>>({})
  const loadingChannels = ref(false)
  const loadingMessages = ref(false)
  const wsConnected = ref(false)

  let socket: WebSocket | null = null
  let shouldReconnect = false

  const selectedChannel = computed(() =>
    channels.value.find(c => c.id === selectedChannelId.value) || null,
  )

  const currentMessages = computed(() =>
    selectedChannelId.value ? (messagesMap.value[selectedChannelId.value] || []) : [],
  )

  const totalUnreadCount = computed(() =>
    channels.value.reduce((acc, c) => acc + (c.unread_count || 0), 0),
  )

  async function fetchChannels() {
    loadingChannels.value = true
    try {
      const res = await api.get<ChatChannel[]>('/support/channels')
      if (res.success && Array.isArray(res.data)) {
        channels.value = res.data
        if (!selectedChannelId.value && channels.value.length > 0) {
          selectedChannelId.value = channels.value[0].id
        }
      }
    } finally {
      loadingChannels.value = false
    }
  }

  async function fetchMessages(channelId: string) {
    loadingMessages.value = true
    try {
      const res = await api.get<ChatMessage[]>(`/support/channels/${channelId}/messages`)
      if (res.success && Array.isArray(res.data)) {
        messagesMap.value[channelId] = res.data
      }
    } finally {
      loadingMessages.value = false
    }
  }

  async function selectChannel(c: ChatChannel) {
    selectedChannelId.value = c.id
    if (c.unread_count > 0) {
      c.unread_count = 0
      await api.post(`/support/channels/${c.id}/read`, {})
    }
    await fetchMessages(c.id)
  }

  async function sendMessage(channelId: string, text: string, attachments: ChatAttachment[] = []) {
    const res = await api.post<ChatMessage>(`/support/channels/${channelId}/messages`, {
      message_text: text,
      sender_name: 'Store Staff',
      sender_role: 'Staff',
      attachments,
    })
    if (res.success && res.data) {
      appendMessage(channelId, res.data)
    }
    return res
  }

  async function createChannel(payload: Record<string, any>) {
    const res = await api.post<ChatChannel>('/support/channels', payload)
    if (res.success && res.data) {
      await fetchChannels()
    }
    return res
  }

  function appendMessage(channelId: string, msg: ChatMessage) {
    const list = messagesMap.value[channelId] || []
    if (!list.some(m => m.id === msg.id)) {
      messagesMap.value[channelId] = [...list, msg]
    }
  }

  function handleWSEvent(raw: string) {
    try {
      const ev = JSON.parse(raw) as {
        type: string
        channel_id?: string
        ticket_id?: string
        payload?: any
      }
      if (ev.type === 'chat:message:receive' && ev.channel_id && ev.payload) {
        appendMessage(ev.channel_id, ev.payload as ChatMessage)
        if (ev.channel_id !== selectedChannelId.value) {
          const ch = channels.value.find(c => c.id === ev.channel_id)
          if (ch) ch.unread_count = (ch.unread_count || 0) + 1
        }
      } else if (ev.type === 'chat:typing:indicator' && ev.channel_id && ev.payload?.user_id) {
        const uid = String(ev.payload.user_id)
        const current = new Set(typingUsers.value[ev.channel_id] || [])
        if (ev.payload.is_typing) current.add(uid)
        else current.delete(uid)
        typingUsers.value[ev.channel_id] = [...current]
      } else if (ev.type === 'user:presence:update' && ev.payload?.user_id) {
        onlineUsers.value[String(ev.payload.user_id)] = ev.payload.status === 'online'
      } else if (ev.type === 'ticket:status:changed' && ev.payload) {
        useTicketsStore().applyStatusEvent(ev.payload)
      }
    } catch {
      // Ignore malformed WebSocket frames.
    }
  }

  function connectWS(token: string) {
    if (typeof window === 'undefined' || !token) return
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
      return
    }
    shouldReconnect = true
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const url = `${proto}//${window.location.host}/api/v1/support/ws?token=${encodeURIComponent(token)}`
    socket = new WebSocket(url)
    socket.onopen = () => {
      wsConnected.value = true
    }
    socket.onmessage = (msg) => {
      handleWSEvent(String(msg.data))
    }
    socket.onclose = () => {
      wsConnected.value = false
      socket = null
      if (shouldReconnect) {
        setTimeout(() => {
          if (shouldReconnect) connectWS(token)
        }, 5000)
      }
    }
  }

  function sendTyping(channelId: string, isTyping: boolean) {
    if (socket && socket.readyState === WebSocket.OPEN) {
      socket.send(JSON.stringify({ type: 'chat:typing:indicator', channel_id: channelId, is_typing: isTyping }))
    }
  }

  function disconnectWS() {
    shouldReconnect = false
    if (socket) {
      socket.close()
      socket = null
    }
    wsConnected.value = false
  }

  return {
    channels,
    messagesMap,
    selectedChannelId,
    selectedChannel,
    currentMessages,
    totalUnreadCount,
    typingUsers,
    onlineUsers,
    loadingChannels,
    loadingMessages,
    wsConnected,
    fetchChannels,
    fetchMessages,
    selectChannel,
    sendMessage,
    createChannel,
    handleWSEvent,
    connectWS,
    sendTyping,
    disconnectWS,
  }
})
