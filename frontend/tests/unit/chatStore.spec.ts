import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useChatStore } from '~/stores/chat'
import { useTicketsStore } from '~/stores/tickets'

vi.mock('~/composables/useApi', () => ({
  useApi: () => ({
    get: vi.fn().mockResolvedValue({ success: true, data: [] }),
    post: vi.fn().mockResolvedValue({ success: true, data: {} }),
  }),
}))

describe('useChatStore & useTicketsStore WebSocket events', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('handles chat:message:receive, increments unread for unselected channel, and clears on select', async () => {
    const chat = useChatStore()
    chat.channels = [
      { id: 'c1', name: '#general', channel_type: 'department', unread_count: 0 },
      { id: 'c2', name: '#warehouse', channel_type: 'department', unread_count: 0 },
    ]
    chat.selectedChannelId = 'c1'

    chat.handleWSEvent(JSON.stringify({
      type: 'chat:message:receive',
      channel_id: 'c2',
      payload: {
        id: 'm1',
        channel_id: 'c2',
        sender_name: 'Bob',
        sender_role: 'Staff',
        message_text: 'Stock arrived',
        created_at: '2026-12-23T08:00:00Z',
      },
    }))

    expect(chat.totalUnreadCount).toBe(1)
    expect(chat.messagesMap.c2).toHaveLength(1)

    await chat.selectChannel(chat.channels[1])
    expect(chat.totalUnreadCount).toBe(0)
  })

  it('tracks typing indicators, presence, and ticket:status:changed', () => {
    const chat = useChatStore()
    const tickets = useTicketsStore()
    tickets.tickets = [{ id: 't1', status: 'new' } as any]

    chat.handleWSEvent(JSON.stringify({
      type: 'chat:typing:indicator',
      channel_id: 'c1',
      payload: { user_id: 'u1', is_typing: true },
    }))
    expect(chat.typingUsers.c1).toEqual(['u1'])

    chat.handleWSEvent(JSON.stringify({
      type: 'user:presence:update',
      payload: { user_id: 'u1', status: 'online' },
    }))
    expect(chat.onlineUsers.u1).toBe(true)

    chat.handleWSEvent(JSON.stringify({
      type: 'ticket:status:changed',
      payload: { id: 't1', status: 'resolved' },
    }))
    expect(tickets.tickets[0].status).toBe('resolved')
  })
})
