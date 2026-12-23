<template>
  <div class="space-y-6">
    <!-- Page Header with Actions -->
    <BasePageHeader
      title="Team Chat & Support Desk"
      subtitle="Real-Time Branch Communication, Contextual Transaction Threads, and SLA-Driven Support Escalations"
      icon="ri-question-answer-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="activeView = 'chat'"
          >
            <i class="ri-chat-3-line mr-2" />
            Team Chat
          </BaseButton>

          <BaseButton
            variant="primary"
            size="sm"
            @click="openNewTicketModal"
          >
            <i class="ri-add-line mr-2" />
            New Ticket
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Support Desk KPI Metric Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Open Tickets</span>
          <i class="ri-inbox-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ openTicketCount }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Active queue requiring action</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Urgent / SLA Alert</span>
          <i class="ri-alarm-warning-line text-lg text-rose-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-rose-600 dark:text-rose-400">
          {{ urgentTicketCount }}
        </div>
        <span class="text-xs text-rose-600 dark:text-rose-400 font-medium mt-2">Urgent tickets still open</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Avg Resolution Time</span>
          <i class="ri-time-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ avgResolutionLabel }}
        </div>
        <span
          :class="[
            'text-xs font-medium mt-2',
            slaPercent === null ? 'text-neutral-400' : slaPercent >= 90 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400',
          ]"
        >{{ slaLabel }}</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Team Channels</span>
          <i class="ri-hashtag text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ channels.length }}
        </div>
        <span class="text-xs text-neutral-400 mt-2">Branch, dept & order threads</span>
      </BaseCard>
    </div>

    <!-- View Switcher Tabs -->
    <div class="border-b border-neutral-200 dark:border-neutral-800">
      <nav class="flex space-x-6">
        <button
          :class="[
            'pb-4 px-2 text-xs font-medium border-b-2 flex items-center gap-2 transition-colors cursor-pointer',
            activeView === 'tickets'
              ? 'border-primary text-primary font-semibold'
              : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
          ]"
          @click="activeView = 'tickets'"
        >
          <i class="ri-ticket-line text-base" />
          <span>Support Ticket Desk</span>
          <span class="px-2 py-0 rounded-full text-xs bg-primary-tint text-primary font-mono">
            {{ kpiTickets.length }}
          </span>
        </button>

        <button
          :class="[
            'pb-4 px-2 text-xs font-medium border-b-2 flex items-center gap-2 transition-colors cursor-pointer',
            activeView === 'chat'
              ? 'border-primary text-primary font-semibold'
              : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
          ]"
          @click="activeView = 'chat'"
        >
          <i class="ri-chat-3-line text-base" />
          <span>Real-Time Team Channels</span>
          <span
            v-if="totalUnreadChat > 0"
            class="px-2 py-0 rounded-full text-xs bg-rose-500 text-white font-mono"
          >
            {{ totalUnreadChat }}
          </span>
        </button>
      </nav>
    </div>

    <!-- VIEW 1: Support Ticket Desk -->
    <div v-if="activeView === 'tickets'" class="space-y-6">
      <BaseCard class="p-6">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-4">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Support Ticket Queue
            </h4>
            <p class="text-xs text-neutral-500">
              Hardware issues, stock discrepancies, and customer support inquiries
            </p>
          </div>

        </div>

        <div class="flex flex-wrap items-center gap-2 mb-4">
          <BaseInput v-model="searchQuery" placeholder="Search title, number, reporter..." class="w-64" />
          <select v-model="statusFilter" class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option value="all">All Statuses</option>
            <option v-for="st in TICKET_STATUSES" :key="st.value" :value="st.value">{{ st.label }}</option>
          </select>
          <select v-model="priorityFilter" class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option value="all">All Priorities</option>
            <option value="urgent">Urgent</option>
            <option value="high">High</option>
            <option value="medium">Medium</option>
            <option value="low">Low</option>
          </select>
          <select v-model="categoryFilter" class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option value="all">All Categories</option>
            <option v-for="c in TICKET_CATEGORIES" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
          <select v-model="assigneeFilter" class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option value="all">Anyone</option>
            <option value="me">Assigned to me</option>
            <option value="unassigned">Unassigned</option>
            <option v-for="a in assignees" :key="a.id" :value="a.id">{{ a.full_name }}</option>
          </select>
          <BaseButton variant="secondary" size="sm" :loading="isLoadingTickets" @click="fetchTickets">
            <i class="ri-refresh-line mr-1" />
            Refresh
          </BaseButton>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">Ticket #</th>
                <th class="py-2 px-4 font-medium">Title & Category</th>
                <th class="py-2 px-4 font-medium">Source</th>
                <th class="py-2 px-4 font-medium">Priority</th>
                <th class="py-2 px-4 font-medium">Assigned To</th>
                <th class="py-2 px-4 font-medium">SLA Target</th>
                <th class="py-2 px-4 font-medium text-center">Status</th>
                <th class="py-2 px-4 font-medium text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr
                v-for="t in tickets"
                :key="t.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/40 cursor-pointer transition-colors"
                @click="openTicketDrawer(t)"
              >
                <td class="py-2 px-4 font-mono font-medium text-primary">
                  {{ t.ticket_number }}
                </td>
                <td class="py-2 px-4">
                  <div class="font-medium text-neutral-900 dark:text-neutral-100">
                    {{ t.title }}
                  </div>
                  <div class="text-xs text-neutral-500 font-mono">
                    {{ t.category }}
                  </div>
                </td>
                <td class="py-2 px-4">
                  <span class="inline-flex items-center gap-1 text-xs text-neutral-600 dark:text-neutral-400">
                    <i :class="t.source === 'email' ? 'ri-mail-line text-emerald-500' : 'ri-user-line text-primary'" />
                    {{ t.source === 'email' ? 'Email' : 'Internal Staff' }}
                  </span>
                </td>
                <td class="py-2 px-4">
                  <BaseBadge
                    :variant="t.priority === 'urgent' ? 'danger' : t.priority === 'high' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ t.priority.toUpperCase() }}
                  </BaseBadge>
                </td>
                <td class="py-2 px-4 text-neutral-700 dark:text-neutral-300 font-medium">
                  {{ t.assigned_to || 'Unassigned' }}
                </td>
                <td class="py-2 px-4 font-mono text-xs">
                  <span :class="isOverdue(t.sla_due_at) ? 'text-rose-600 dark:text-rose-400 font-semibold' : 'text-neutral-500'">
                    {{ formatTime(t.sla_due_at) }}
                  </span>
                </td>
                <td class="py-2 px-4 text-center">
                  <BaseBadge
                    :variant="t.status === 'resolved' || t.status === 'closed' ? 'success' : t.status === 'in_progress' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ statusLabel(t.status) }}
                  </BaseBadge>
                </td>
                <td class="py-2 px-4 text-right">
                  <BaseButton variant="ghost" size="sm" @click.stop="openTicketDrawer(t)">
                    <i class="ri-arrow-right-s-line" />
                  </BaseButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </div>

    <!-- VIEW 2: Real-Time Team Channels & Transaction Threads -->
    <div v-if="activeView === 'chat'" class="grid grid-cols-1 md:grid-cols-3 gap-6">
      <!-- Channels Navigation Sidebar -->
      <BaseCard class="p-4 md:col-span-1 space-y-4">
        <div class="flex items-center justify-between pb-2 border-b border-neutral-200 dark:border-neutral-800">
          <span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Channels ({{ channels.length }})</span>
          <BaseButton v-can="'chat:channel:create'" variant="secondary" size="sm" @click="openCreateChannel">
            <i class="ri-add-line mr-1" />
            New
          </BaseButton>
        </div>

        <div class="space-y-1">
          <p v-if="channels.length === 0 && !isLoadingChannels" class="text-xs text-neutral-400 py-4 text-center">
            No channels yet. Click "New" to start a channel or DM.
          </p>
          <button
            v-for="c in channels"
            :key="c.id"
            :class="[
              'w-full text-left px-3 py-2 rounded-md text-xs font-medium flex items-center justify-between transition-colors cursor-pointer',
              selectedChannel?.id === c.id
                ? 'bg-primary-tint text-primary dark:bg-primary/20 dark:text-neutral-100 font-semibold'
                : 'text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800'
            ]"
            @click="selectChannel(c)"
          >
            <div class="flex items-center gap-2 truncate">
              <i
                :class="[
                  c.channel_type === 'branch' ? 'ri-store-2-line text-primary' :
                  c.channel_type === 'direct' ? 'ri-user-smile-line text-emerald-500' :
                  c.channel_type === 'transaction' ? 'ri-file-transfer-line text-cyan-500' : 'ri-hashtag text-neutral-400'
                ]"
              />
              <span class="truncate">{{ c.name }}</span>
            </div>
            <span
              v-if="c.unread_count > 0"
              class="px-2 py-0 text-xs rounded-full bg-rose-500 text-white font-mono"
            >
              {{ c.unread_count }}
            </span>
          </button>
        </div>
      </BaseCard>

      <!-- Active Chat Conversation Stream -->
      <BaseCard class="p-6 md:col-span-2 flex flex-col justify-between min-h-[480px]">
        <div>
          <!-- Channel Header -->
          <div class="flex items-center justify-between pb-4 border-b border-neutral-200 dark:border-neutral-800 mb-4">
            <div class="flex items-center gap-2">
              <i class="ri-hashtag text-primary text-lg" />
              <div>
                <h4 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ selectedChannel?.name || 'Select a channel' }}
                </h4>
                <p class="text-xs text-neutral-500">
                  {{ selectedChannel?.channel_type === 'transaction' ? 'Contextual transaction discussion thread' : 'Real-time internal team messaging' }}
                </p>
              </div>
            </div>
          </div>

          <!-- Messages Stream -->
          <div class="space-y-4 max-h-80 overflow-y-auto pr-2">
            <div
              v-for="msg in currentMessages"
              :key="msg.id"
              class="space-y-1"
            >
              <div class="flex items-center gap-2 text-xs">
                <span class="font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ msg.sender_name }}
                </span>
                <span class="px-2 py-0 text-xs rounded-xs bg-neutral-100 dark:bg-neutral-800 text-neutral-500 font-mono">
                  {{ msg.sender_role }}
                </span>
                <span class="text-neutral-400 font-mono text-xs ml-auto">
                  {{ formatTime(msg.created_at) }}
                </span>
              </div>
              <div class="p-3 rounded-md bg-neutral-100 dark:bg-neutral-800/60 text-xs text-neutral-800 dark:text-neutral-200 leading-relaxed space-y-2">
                <p>{{ msg.message_text }}</p>
                <div v-if="msg.attachments && msg.attachments.length > 0" class="flex flex-wrap gap-2">
                  <a
                    v-for="(att, idx) in msg.attachments"
                    :key="idx"
                    :href="att.url"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="inline-flex items-center gap-1 px-2 py-1 rounded bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-700 text-primary hover:underline font-mono"
                  >
                    <i class="ri-attachment-2" />
                    <span>{{ att.name || 'Attachment' }}</span>
                  </a>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Chat Input Bar -->
        <div class="pt-4 border-t border-neutral-200 dark:border-neutral-800 space-y-2">
          <div v-if="showAttachInput" class="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <BaseInput v-model="chatAttachName" placeholder="Attachment name (e.g. invoice.pdf)" />
            <BaseInput v-model="chatAttachUrl" placeholder="Attachment URL (https://...)" />
          </div>
          <div v-if="selectedChannel && (typingUsers[selectedChannel.id]?.length || 0) > 0" class="text-xs text-primary italic">
            Teammate is typing...
          </div>
          <div class="flex items-center gap-2">
            <BaseButton variant="secondary" size="sm" title="Attach file link" @click="showAttachInput = !showAttachInput">
              <i class="ri-attachment-2" />
            </BaseButton>
            <BaseInput
              v-model="chatInput"
              placeholder="Send message to channel..."
              class="flex-1"
              @input="onChatInput"
              @keyup.enter="sendChatMessage"
            />
            <BaseButton variant="primary" size="sm" :loading="isSendingMessage" @click="sendChatMessage">
              <i class="ri-send-plane-fill mr-2" />
              Send
            </BaseButton>
          </div>
        </div>
      </BaseCard>
    </div>

    <BaseDrawer
      v-model="showChannelDrawer"
      title="New Channel or Direct Message"
      subtitle="Create a team channel or start a private 1-on-1 conversation"
      size="md"
    >
      <form class="space-y-4 text-xs" @submit.prevent="submitCreateChannel">
        <p v-if="channelError" role="alert" class="text-xs text-status-danger">{{ channelError }}</p>

        <label class="block">
          <span class="block font-medium text-neutral-700 dark:text-neutral-300 mb-2">Channel Type</span>
          <select
            v-model="channelForm.channel_type"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100"
          >
            <option value="department">Department Channel</option>
            <option value="branch">Branch / Store Channel</option>
            <option value="direct">Direct Message (1-on-1)</option>
          </select>
        </label>

        <label v-if="channelForm.channel_type === 'direct'" class="block">
          <span class="block font-medium text-neutral-700 dark:text-neutral-300 mb-2">Staff Member *</span>
          <select
            v-model="channelForm.target_user_id"
            required
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100"
          >
            <option value="" disabled>Select teammate...</option>
            <option v-for="u in assignees" :key="u.id" :value="u.id">{{ u.full_name }}</option>
          </select>
        </label>

        <label v-else class="block">
          <span class="block font-medium text-neutral-700 dark:text-neutral-300 mb-2">Channel Name *</span>
          <input
            v-model="channelForm.name"
            type="text"
            required
            placeholder="e.g. #warehouse-ops"
            class="w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100"
          >
        </label>
      </form>
      <template #footer>
        <div class="flex justify-end gap-2 w-full">
          <BaseButton variant="secondary" size="sm" @click="showChannelDrawer = false">Cancel</BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isCreatingChannel" @click="submitCreateChannel">
            Create
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <TicketDetailDrawer
      v-model="showTicketDrawer"
      :ticket="activeTicket"
      :comments="activeComments"
      :assignees="assignees"
      :busy="isUpdatingTicket"
      :posting="isPostingComment"
      :error="drawerError"
      @assign="assignTicket"
      @status="updateStatus"
      @comment="postTicketComment"
    />

    <TicketCreateDrawer
      v-model="showCreateModal"
      :assignees="assignees"
      :submitting="isSubmittingTicket"
      :error="createError"
      @submit="submitNewTicket"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { storeToRefs } from 'pinia'
import { TICKET_CATEGORIES, TICKET_STATUSES, statusLabel, type Assignee, type Ticket, type TicketComment } from '~/utils/supportTypes'
import { avgResolutionMinutes, slaCompliancePercent, formatDuration } from '~/utils/supportKpis'
import { useToast } from '~/composables/useToast'
import { useChatStore, type ChatChannel as Channel, type ChatMessage as Message } from '~/stores/chat'
import { useTicketsStore } from '~/stores/tickets'
import { useAuthStore } from '~/stores/auth'
import TicketDetailDrawer from '~/components/support/TicketDetailDrawer.vue'
import TicketCreateDrawer from '~/components/support/TicketCreateDrawer.vue'

const api = useApi()
const toast = useToast()
const chatStore = useChatStore()
const ticketsStore = useTicketsStore()
const authStore = useAuthStore()

const activeView = ref<'tickets' | 'chat'>('tickets')
const statusFilter = ref('all')
const priorityFilter = ref('all')
const categoryFilter = ref('all')
const assigneeFilter = ref('all')
const searchQuery = ref('')
const showTicketDrawer = ref(false)
const showCreateModal = ref(false)
const showChannelDrawer = ref(false)

const chatInput = ref('')
const showAttachInput = ref(false)
const chatAttachName = ref('')
const chatAttachUrl = ref('')
const isCreatingChannel = ref(false)
const channelError = ref('')
const channelForm = reactive({
  channel_type: 'department',
  name: '',
  target_user_id: '',
})

const isLoadingTickets = ref(false)
const isUpdatingTicket = ref(false)
const isPostingComment = ref(false)
const isSubmittingTicket = ref(false)
const isLoadingChannels = ref(false)
const isLoadingMessages = ref(false)
const isSendingMessage = ref(false)
const drawerError = ref('')
const createError = ref('')

interface Channel {
  id: string
  name: string
  channel_type: string
  unread_count: number
}

interface ChatAttachment {
  name: string
  url: string
}

interface Message {
  id: string
  channel_id: string
  sender_name: string
  sender_role: string
  message_text: string
  attachments?: ChatAttachment[]
  created_at: string
}


const { tickets, kpiTickets, assignees, commentsMap } = storeToRefs(ticketsStore)
const { channels, messagesMap, selectedChannel, currentMessages, typingUsers } = storeToRefs(chatStore)

const activeTicket = ref<Ticket | null>(null)

const activeComments = computed(() => {
  if (!activeTicket.value) return []
  return commentsMap.value[activeTicket.value.id] || []
})

const openTicketCount = computed(() => {
  return kpiTickets.value.filter((t) => t.status !== 'closed' && t.status !== 'resolved').length
})

const urgentTicketCount = computed(() => {
  return kpiTickets.value.filter((t) => t.priority === 'urgent' && t.status !== 'closed' && t.status !== 'resolved').length
})

const avgResolutionLabel = computed(() => formatDuration(avgResolutionMinutes(kpiTickets.value)))
const slaPercent = computed(() => slaCompliancePercent(kpiTickets.value))
const slaLabel = computed(() =>
  slaPercent.value === null ? 'No SLA data yet' : `${slaPercent.value.toFixed(1)}% within SLA target`,
)

const totalUnreadChat = computed(() => {
  return channels.value.reduce((acc, c) => acc + c.unread_count, 0)
})

const filterQuery = computed(() => {
  const p = new URLSearchParams()
  if (statusFilter.value !== 'all') p.set('status', statusFilter.value)
  if (priorityFilter.value !== 'all') p.set('priority', priorityFilter.value)
  if (categoryFilter.value !== 'all') p.set('category', categoryFilter.value)
  if (assigneeFilter.value !== 'all') p.set('assigned_to', assigneeFilter.value)
  if (searchQuery.value.trim()) p.set('q', searchQuery.value.trim())
  const q = p.toString()
  return q ? `?${q}` : ''
})

const errMsg = (res: { error?: { message?: string } }, fallback: string) => res.error?.message || fallback

const fetchTickets = async () => {
  isLoadingTickets.value = true
  try {
    const query = filterQuery.value
    const res = await api.get<Ticket[]>(`/support/tickets${query}`)
    if (res.success && Array.isArray(res.data)) {
      tickets.value = res.data
      if (!query) {
        kpiTickets.value = res.data
      } else {
        const all = await api.get<Ticket[]>('/support/tickets')
        if (all.success && Array.isArray(all.data)) kpiTickets.value = all.data
      }
    } else {
      toast.warning(errMsg(res, 'Could not load tickets'))
    }
  } catch (err) {
    console.error('Failed to fetch support tickets', err)
  } finally {
    isLoadingTickets.value = false
  }
}

const fetchAssignees = async () => {
  const res = await api.get<Assignee[]>('/support/assignees')
  if (res.success && Array.isArray(res.data)) assignees.value = res.data
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(filterQuery, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(fetchTickets, 250)
})
onBeforeUnmount(() => clearTimeout(searchTimer))

const replaceTicket = (t: Ticket) => {
  const idx = tickets.value.findIndex((item) => item.id === t.id)
  if (idx !== -1) tickets.value[idx] = t
  const k = kpiTickets.value.findIndex((item) => item.id === t.id)
  if (k !== -1) kpiTickets.value[k] = t
  if (activeTicket.value?.id === t.id) activeTicket.value = t
}

const openTicketDrawer = async (t: Ticket) => {
  activeTicket.value = { ...t }
  drawerError.value = ''
  showTicketDrawer.value = true
  const res = await api.get<{ ticket: Ticket; comments: TicketComment[] }>(`/support/tickets/${t.id}`)
  if (res.success && res.data) {
    if (res.data.ticket) replaceTicket(res.data.ticket)
    if (Array.isArray(res.data.comments)) commentsMap.value[t.id] = res.data.comments
  } else {
    drawerError.value = errMsg(res, 'Could not load ticket details')
  }
}

const openNewTicketModal = () => {
  createError.value = ''
  showCreateModal.value = true
}

const submitNewTicket = async (form: { title: string; description: string; category: string; priority: string; assigned_user_id?: string }) => {
  isSubmittingTicket.value = true
  createError.value = ''
  try {
    const res = await api.post<Ticket>('/support/tickets', { ...form, source: 'internal_staff', reporter_name: 'Store Staff' })
    if (res.success && res.data) {
      showCreateModal.value = false
      toast.success(`Ticket ${res.data.ticket_number} created`)
      await fetchTickets()
    } else {
      createError.value = errMsg(res, 'Could not create the ticket')
    }
  } finally {
    isSubmittingTicket.value = false
  }
}

const updateStatus = async (status: string) => {
  if (!activeTicket.value) return
  isUpdatingTicket.value = true
  drawerError.value = ''
  try {
    const res = await api.patch<Ticket>(`/support/tickets/${activeTicket.value.id}/status`, { status })
    if (res.success && res.data) replaceTicket(res.data)
    else drawerError.value = errMsg(res, 'Could not update the status')
  } finally {
    isUpdatingTicket.value = false
  }
}

const assignTicket = async (userId: string | null) => {
  if (!activeTicket.value) return
  isUpdatingTicket.value = true
  drawerError.value = ''
  try {
    const res = await api.patch<Ticket>(`/support/tickets/${activeTicket.value.id}/assign`, { assigned_user_id: userId })
    if (res.success && res.data) {
      replaceTicket(res.data)
      toast.success(userId ? `Assigned to ${res.data.assigned_to}` : 'Ticket unassigned')
    } else {
      drawerError.value = errMsg(res, 'Could not assign the ticket')
    }
  } finally {
    isUpdatingTicket.value = false
  }
}

const postTicketComment = async (payload: { text: string; internal: boolean }) => {
  if (!activeTicket.value) return
  isPostingComment.value = true
  drawerError.value = ''
  const id = activeTicket.value.id
  try {
    const res = await api.post<TicketComment>(`/support/tickets/${id}/comments`, {
      author_name: 'Store Staff',
      comment_text: payload.text,
      is_internal_note: payload.internal,
    })
    if (res.success && res.data) {
      commentsMap.value[id] = [...(commentsMap.value[id] || []), res.data]
      const t = tickets.value.find((item) => item.id === id)
      if (t) t.comments_count = (t.comments_count || 0) + 1
    } else {
      drawerError.value = errMsg(res, 'Could not post the comment')
    }
  } finally {
    isPostingComment.value = false
  }
}

const fetchChannels = () => chatStore.fetchChannels()
const fetchChannelMessages = (channelId: string) => chatStore.fetchMessages(channelId)
const selectChannel = (c: Channel) => chatStore.selectChannel(c)

let typingTimer: ReturnType<typeof setTimeout> | undefined
const onChatInput = () => {
  if (!selectedChannel.value) return
  chatStore.sendTyping(selectedChannel.value.id, true)
  clearTimeout(typingTimer)
  typingTimer = setTimeout(() => {
    if (selectedChannel.value) chatStore.sendTyping(selectedChannel.value.id, false)
  }, 1500)
}

const openCreateChannel = () => {
  channelError.value = ''
  channelForm.channel_type = 'department'
  channelForm.name = ''
  channelForm.target_user_id = assignees.value[0]?.id || ''
  showChannelDrawer.value = true
}

const submitCreateChannel = async () => {
  channelError.value = ''
  isCreatingChannel.value = true
  try {
    const payload = channelForm.channel_type === 'direct'
      ? { channel_type: 'direct', target_user_id: channelForm.target_user_id }
      : { channel_type: channelForm.channel_type, name: channelForm.name }
    const res = await api.post<Channel>('/support/channels', payload)
    if (!res.success || !res.data) {
      channelError.value = res.error?.message || 'Failed to create channel'
      return
    }
    showChannelDrawer.value = false
    await fetchChannels()
    const created = channels.value.find(c => c.id === res.data!.id) || res.data
    await selectChannel(created)
  } finally {
    isCreatingChannel.value = false
  }
}

const sendChatMessage = async () => {
  if ((!chatInput.value.trim() && !chatAttachUrl.value.trim()) || !selectedChannel.value) return
  isSendingMessage.value = true
  const text = chatInput.value.trim()
  try {
    const attachments = chatAttachUrl.value.trim()
      ? [{ name: chatAttachName.value.trim() || 'Attachment', url: chatAttachUrl.value.trim() }]
      : []
    const payload = {
      message_text: text,
      sender_name: 'Store Staff',
      sender_role: 'Staff',
      attachments,
    }
    const res = await api.post<Message>(`/support/channels/${selectedChannel.value.id}/messages`, payload)
    if (res.success && res.data) {
      if (!messagesMap.value[selectedChannel.value.id]) {
        messagesMap.value[selectedChannel.value.id] = []
      }
      messagesMap.value[selectedChannel.value.id].push(res.data)
      chatInput.value = ''
      chatAttachName.value = ''
      chatAttachUrl.value = ''
      showAttachInput.value = false
    }
  } catch (err) {
    console.error('Failed to send chat message', err)
  } finally {
    isSendingMessage.value = false
  }
}

const isOverdue = (dueIso: string) => {
  return new Date(dueIso) < new Date()
}

const formatTime = (iso: string) => {
  const d = new Date(iso)
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

onMounted(() => {
  fetchTickets()
  fetchAssignees()
  if (authStore.accessToken) {
    chatStore.connectWS(authStore.accessToken)
  }
  fetchChannels().then(() => {
    if (selectedChannel.value) {
      fetchChannelMessages(selectedChannel.value.id)
    }
  })
})
</script>
