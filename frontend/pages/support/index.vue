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
        <span class="text-xs text-rose-600 dark:text-rose-400 font-medium mt-2">&lt; 30 min resolution window</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Avg Resolution Time</span>
          <i class="ri-time-line text-lg text-emerald-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          42 mins
        </div>
        <span class="text-xs text-emerald-600 dark:text-emerald-400 font-medium mt-2">Within Target SLA (96.8%)</span>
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
            {{ tickets.length }}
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
              Hardware issues, stock discrepancies, and customer WhatsApp inquiries
            </p>
          </div>

          <!-- Status Filters -->
          <div class="flex items-center gap-2">
            <select
              v-model="statusFilter"
              class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
              @change="fetchTickets"
            >
              <option value="all">All Statuses</option>
              <option value="new">New</option>
              <option value="assigned">Assigned</option>
              <option value="in_progress">In Progress</option>
              <option value="resolved">Resolved</option>
              <option value="closed">Closed</option>
            </select>
            <BaseButton variant="secondary" size="sm" :loading="isLoadingTickets" @click="fetchTickets">
              <i class="ri-refresh-line mr-1" />
              Refresh
            </BaseButton>
          </div>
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
                v-for="t in filteredTickets"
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
                    <i :class="t.source === 'whatsapp' ? 'ri-whatsapp-line text-emerald-500' : 'ri-user-line text-primary'" />
                    {{ t.source === 'whatsapp' ? 'WhatsApp' : 'Internal Staff' }}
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
                    :variant="t.status === 'resolved' ? 'success' : t.status === 'in_progress' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ t.status.replace('_', ' ') }}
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
          <span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Channels</span>
          <span class="text-xs text-neutral-400 font-mono">{{ channels.length }} active</span>
        </div>

        <div class="space-y-1">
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
              <div class="p-3 rounded-md bg-neutral-100 dark:bg-neutral-800/60 text-xs text-neutral-800 dark:text-neutral-200 leading-relaxed">
                {{ msg.message_text }}
              </div>
            </div>
          </div>
        </div>

        <!-- Chat Input Bar -->
        <div class="pt-4 border-t border-neutral-200 dark:border-neutral-800 flex items-center gap-2">
          <BaseInput
            v-model="chatInput"
            placeholder="Send message to channel..."
            class="flex-1"
            @keyup.enter="sendChatMessage"
          />
          <BaseButton variant="primary" size="sm" :loading="isSendingMessage" @click="sendChatMessage">
            <i class="ri-send-plane-fill mr-2" />
            Send
          </BaseButton>
        </div>
      </BaseCard>
    </div>

    <!-- Ticket Detail & Response Drawer Modal -->
    <BaseModal
      v-model="showTicketDrawer"
      :title="`Ticket: ${activeTicket?.ticket_number || ''}`"
      size="lg"
    >
      <div v-if="activeTicket" class="space-y-6">
        <!-- Ticket Header Info -->
        <div class="p-4 rounded-sm bg-neutral-50 dark:bg-neutral-900/40 border border-neutral-200 dark:border-neutral-800 space-y-2">
          <div class="flex items-center justify-between">
            <h4 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">
              {{ activeTicket.title }}
            </h4>
            <BaseBadge
              :variant="activeTicket.priority === 'urgent' ? 'danger' : 'warning'"
              size="sm"
            >
              {{ activeTicket.priority.toUpperCase() }}
            </BaseBadge>
          </div>
          <p class="text-xs text-neutral-600 dark:text-neutral-400">
            {{ activeTicket.description }}
          </p>
          <div class="flex flex-wrap items-center gap-4 text-xs text-neutral-500 pt-2 border-t border-neutral-200 dark:border-neutral-800">
            <span>Reporter: <strong>{{ activeTicket.reporter_name }}</strong></span>
            <span>Assigned: <strong>{{ activeTicket.assigned_to }}</strong></span>
            <span>SLA Target: <strong class="font-mono">{{ formatTime(activeTicket.sla_due_at) }}</strong></span>
          </div>
        </div>

        <!-- Status Transition Picker -->
        <div class="flex items-center gap-2">
          <span class="text-xs font-medium text-neutral-600 dark:text-neutral-400">Update Status:</span>
          <select
            v-model="activeTicket.status"
            :disabled="isUpdatingStatus"
            class="text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-1 focus:border-primary focus:outline-hidden"
            @change="updateStatus"
          >
            <option value="new">New</option>
            <option value="assigned">Assigned</option>
            <option value="in_progress">In Progress</option>
            <option value="pending_customer">Pending Customer</option>
            <option value="resolved">Resolved</option>
            <option value="closed">Closed</option>
          </select>
        </div>

        <!-- Comments and Internal Staff Notes Thread -->
        <div class="space-y-4">
          <h5 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Conversation & Internal Notes
          </h5>

          <div class="space-y-3 max-h-60 overflow-y-auto pr-2">
            <div
              v-for="c in activeComments"
              :key="c.id"
              :class="[
                'p-3 rounded-md text-xs space-y-1',
                c.is_internal_note
                  ? 'bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800'
                  : 'bg-neutral-100 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700'
              ]"
            >
              <div class="flex items-center justify-between">
                <span class="font-semibold text-neutral-900 dark:text-neutral-100">
                  {{ c.author_name }}
                </span>
                <span
                  v-if="c.is_internal_note"
                  class="px-2 py-0 text-xs rounded-xs bg-amber-200 text-amber-900 dark:bg-amber-900 dark:text-amber-200 font-medium"
                >
                  Internal Staff Note (Hidden from Customer)
                </span>
                <span class="text-neutral-400 font-mono text-xs">
                  {{ formatTime(c.created_at) }}
                </span>
              </div>
              <p class="text-neutral-800 dark:text-neutral-200 leading-relaxed">
                {{ c.comment_text }}
              </p>
            </div>
          </div>

          <!-- New Comment / Note Box -->
          <div class="space-y-2 pt-2 border-t border-neutral-200 dark:border-neutral-800">
            <div class="flex items-center justify-between">
              <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300">
                Post Response
              </label>
              <div class="flex items-center gap-2">
                <input
                  id="internalNoteCheck"
                  v-model="commentIsInternal"
                  type="checkbox"
                  class="rounded-xs text-primary focus:ring-primary cursor-pointer"
                >
                <label for="internalNoteCheck" class="text-xs text-amber-700 dark:text-amber-300 font-medium cursor-pointer">
                  Private Internal Staff Note
                </label>
              </div>
            </div>

            <BaseTextarea
              v-model="newCommentText"
              :placeholder="commentIsInternal ? 'Add private note for store staff only...' : 'Send public reply to ticket reporter...'"
              rows="3"
            />

            <div class="flex justify-end">
              <BaseButton variant="primary" size="sm" :loading="isPostingComment" @click="postTicketComment">
                <i class="ri-chat-forward-line mr-2" />
                Post {{ commentIsInternal ? 'Internal Note' : 'Reply' }}
              </BaseButton>
            </div>
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex justify-end">
          <BaseButton variant="secondary" size="sm" @click="showTicketDrawer = false">
            Close
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Create Ticket Modal -->
    <BaseModal
      v-model="showCreateModal"
      title="Create Support Ticket / Operational Escalation"
      size="md"
    >
      <div class="space-y-4">
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
            Ticket Title
          </label>
          <BaseInput
            v-model="newTicketForm.title"
            placeholder="e.g. Barcode Scanner Not Reading Code 128"
          />
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Category
            </label>
            <select
              v-model="newTicketForm.category"
              class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
            >
              <option value="pos_hardware">POS Hardware</option>
              <option value="inventory">Inventory & Transfer</option>
              <option value="billing">Billing & Invoice</option>
              <option value="customer">Customer Inquiry</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Priority & SLA
            </label>
            <select
              v-model="newTicketForm.priority"
              class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
            >
              <option value="urgent">Urgent (30 min SLA)</option>
              <option value="high">High (2 hr SLA)</option>
              <option value="medium">Medium (8 hr SLA)</option>
              <option value="low">Low (24 hr SLA)</option>
            </select>
          </div>
        </div>

        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
            Detailed Issue Description
          </label>
          <BaseTextarea
            v-model="newTicketForm.description"
            placeholder="Explain root cause, affected register, or customer details..."
            rows="3"
          />
        </div>
      </div>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <BaseButton variant="secondary" size="sm" @click="showCreateModal = false">
            Cancel
          </BaseButton>
          <BaseButton variant="primary" size="sm" :loading="isSubmittingTicket" @click="submitNewTicket">
            Create Ticket
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'

const api = useApi()

const activeView = ref<'tickets' | 'chat'>('tickets')
const statusFilter = ref('all')
const showTicketDrawer = ref(false)
const showCreateModal = ref(false)

const commentIsInternal = ref(false)
const newCommentText = ref('')
const chatInput = ref('')

const isLoadingTickets = ref(false)
const isLoadingTicketDetails = ref(false)
const isUpdatingStatus = ref(false)
const isPostingComment = ref(false)
const isSubmittingTicket = ref(false)
const isLoadingChannels = ref(false)
const isLoadingMessages = ref(false)
const isSendingMessage = ref(false)

interface Ticket {
  id: string
  ticket_number: string
  title: string
  description: string
  category: string
  source: string
  priority: string
  status: string
  reporter_name: string
  assigned_to: string
  sla_due_at: string
  created_at: string
  comments_count?: number
}

interface Comment {
  id: string
  ticket_id: string
  author_name: string
  comment_text: string
  is_internal_note: boolean
  created_at: string
}

interface Channel {
  id: string
  name: string
  channel_type: string
  unread_count: number
}

interface Message {
  id: string
  channel_id: string
  sender_name: string
  sender_role: string
  message_text: string
  created_at: string
}

const tickets = ref<Ticket[]>([
  {
    id: '81000000-0000-0000-0000-000000000001',
    ticket_number: 'TCK-20261018-001',
    title: 'Thermal Printer ESC/POS Paper Jam on POS Register 01',
    description: 'Cashier reports 80mm thermal receipt cutter jammed during peak lunch hour rush.',
    category: 'pos_hardware',
    source: 'internal_staff',
    priority: 'urgent',
    status: 'in_progress',
    reporter_name: 'Sarah Jenkins (Cashier)',
    assigned_to: 'Alex Rivera (Store IT)',
    sla_due_at: new Date(Date.now() + 20 * 60 * 1000).toISOString(),
    created_at: new Date(Date.now() - 10 * 60 * 1000).toISOString(),
    comments_count: 2,
  },
  {
    id: '81000000-0000-0000-0000-000000000002',
    ticket_number: 'TCK-20261018-002',
    title: 'Customer Inquiry: Payment Confirmation for INV-2026-0089',
    description: 'Apex Retailers asking via WhatsApp whether their wire payment was credited to account.',
    category: 'billing',
    source: 'whatsapp',
    priority: 'medium',
    status: 'assigned',
    reporter_name: 'WhatsApp Inbound',
    assigned_to: 'Elena Rostova (Accountant)',
    sla_due_at: new Date(Date.now() + 6 * 3600 * 1000).toISOString(),
    created_at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
    comments_count: 1,
  },
])

const commentsMap = ref<Record<string, Comment[]>>({
  '81000000-0000-0000-0000-000000000001': [
    {
      id: 'c1',
      ticket_id: '81000000-0000-0000-0000-000000000001',
      author_name: 'Sarah Jenkins',
      comment_text: 'Cutter jammed right after receipt #10492 printed.',
      is_internal_note: false,
      created_at: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
    },
    {
      id: 'c2',
      ticket_id: '81000000-0000-0000-0000-000000000001',
      author_name: 'Alex Rivera',
      comment_text: 'Internal Note: Bringing a replacement thermal head from backup closet.',
      is_internal_note: true,
      created_at: new Date(Date.now() - 4 * 60 * 1000).toISOString(),
    },
  ],
})

const channels = ref<Channel[]>([
  { id: '91000000-0000-0000-0000-000000000001', name: '#downtown-flagship-staff', channel_type: 'branch', unread_count: 0 },
  { id: '91000000-0000-0000-0000-000000000002', name: '#accounting-and-finance', channel_type: 'department', unread_count: 1 },
  { id: '91000000-0000-0000-0000-000000000003', name: 'Thread: Stock Transfer TR-0014', channel_type: 'transaction', unread_count: 0 },
])

const messagesMap = ref<Record<string, Message[]>>({
  '91000000-0000-0000-0000-000000000001': [
    {
      id: 'm1',
      channel_id: '91000000-0000-0000-0000-000000000001',
      sender_name: 'Marcus Vance',
      sender_role: 'Store Manager',
      message_text: 'Good morning team! Remember we have a fresh delivery of artisan coffee arriving at 2 PM.',
      created_at: new Date(Date.now() - 4 * 3600 * 1000).toISOString(),
    },
    {
      id: 'm2',
      channel_id: '91000000-0000-0000-0000-000000000001',
      sender_name: 'Sarah Jenkins',
      sender_role: 'Cashier',
      message_text: 'Got it! Register 01 float has been counted and locked in.',
      created_at: new Date(Date.now() - 3 * 3600 * 1000).toISOString(),
    },
  ],
})

const selectedChannel = ref<Channel | null>(channels.value[0])
const activeTicket = ref<Ticket | null>(null)

const activeComments = computed(() => {
  if (!activeTicket.value) return []
  return commentsMap.value[activeTicket.value.id] || []
})

const currentMessages = computed(() => {
  if (!selectedChannel.value) return []
  return messagesMap.value[selectedChannel.value.id] || []
})

const openTicketCount = computed(() => {
  return tickets.value.filter((t) => t.status !== 'closed' && t.status !== 'resolved').length
})

const urgentTicketCount = computed(() => {
  return tickets.value.filter((t) => t.priority === 'urgent' && t.status !== 'closed').length
})

const totalUnreadChat = computed(() => {
  return channels.value.reduce((acc, c) => acc + c.unread_count, 0)
})

const filteredTickets = computed(() => {
  if (statusFilter.value === 'all') return tickets.value
  return tickets.value.filter((t) => t.status === statusFilter.value)
})

const newTicketForm = ref({
  title: '',
  description: '',
  category: 'pos_hardware',
  priority: 'urgent',
})

const fetchTickets = async () => {
  isLoadingTickets.value = true
  try {
    const query = statusFilter.value !== 'all' ? `?status=${statusFilter.value}` : ''
    const res = await api.get<Ticket[]>(`/support/tickets${query}`)
    if (res.success && Array.isArray(res.data) && res.data.length > 0) {
      tickets.value = res.data
    }
  } catch (err) {
    console.error('Failed to fetch support tickets', err)
  } finally {
    isLoadingTickets.value = false
  }
}

watch(statusFilter, () => {
  fetchTickets()
})

const openTicketDrawer = async (t: Ticket) => {
  activeTicket.value = { ...t }
  showTicketDrawer.value = true
  isLoadingTicketDetails.value = true
  try {
    const res = await api.get<{ ticket: Ticket; comments: Comment[] }>(`/support/tickets/${t.id}`)
    if (res.success && res.data) {
      if (res.data.ticket) {
        activeTicket.value = res.data.ticket
        const idx = tickets.value.findIndex(item => item.id === t.id)
        if (idx !== -1) {
          tickets.value[idx] = res.data.ticket
        }
      }
      if (Array.isArray(res.data.comments)) {
        commentsMap.value[t.id] = res.data.comments
      }
    }
  } catch (err) {
    console.error('Failed to fetch ticket details', err)
  } finally {
    isLoadingTicketDetails.value = false
  }
}

const openNewTicketModal = () => {
  newTicketForm.value = {
    title: '',
    description: '',
    category: 'pos_hardware',
    priority: 'urgent',
  }
  showCreateModal.value = true
}

const submitNewTicket = async () => {
  if (!newTicketForm.value.title.trim()) return
  isSubmittingTicket.value = true
  try {
    const payload = {
      title: newTicketForm.value.title.trim(),
      description: newTicketForm.value.description.trim(),
      category: newTicketForm.value.category,
      priority: newTicketForm.value.priority,
      source: 'internal_staff',
      reporter_name: 'Store Staff',
    }
    const res = await api.post<Ticket>('/support/tickets', payload)
    if (res.success && res.data) {
      tickets.value.unshift(res.data)
      showCreateModal.value = false
    } else {
      const created: Ticket = {
        id: Math.random().toString(),
        ticket_number: `TCK-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}-00${tickets.value.length + 1}`,
        title: newTicketForm.value.title,
        description: newTicketForm.value.description,
        category: newTicketForm.value.category,
        source: 'internal_staff',
        priority: newTicketForm.value.priority,
        status: 'new',
        reporter_name: 'Store Staff',
        assigned_to: 'Unassigned',
        sla_due_at: new Date(Date.now() + 30 * 60 * 1000).toISOString(),
        created_at: new Date().toISOString(),
        comments_count: 0,
      }
      tickets.value.unshift(created)
      showCreateModal.value = false
    }
  } catch (err) {
    console.error('Failed to submit new ticket', err)
  } finally {
    isSubmittingTicket.value = false
  }
}

const updateStatus = async () => {
  if (!activeTicket.value) return
  isUpdatingStatus.value = true
  try {
    const res = await api.patch<any>(`/support/tickets/${activeTicket.value.id}/status`, {
      status: activeTicket.value.status,
    })
    if (res.success) {
      const idx = tickets.value.findIndex(item => item.id === activeTicket.value!.id)
      if (idx !== -1) {
        tickets.value[idx].status = activeTicket.value.status
      }
    }
  } catch (err) {
    console.error('Failed to update ticket status', err)
  } finally {
    isUpdatingStatus.value = false
  }
}

const postTicketComment = async () => {
  if (!newCommentText.value.trim() || !activeTicket.value) return
  isPostingComment.value = true
  const text = newCommentText.value.trim()
  const isInternal = commentIsInternal.value
  try {
    const payload = {
      author_name: 'Store Staff',
      comment_text: text,
      is_internal_note: isInternal,
    }
    const res = await api.post<Comment>(`/support/tickets/${activeTicket.value.id}/comments`, payload)
    if (res.success && res.data) {
      if (!commentsMap.value[activeTicket.value.id]) {
        commentsMap.value[activeTicket.value.id] = []
      }
      commentsMap.value[activeTicket.value.id].push(res.data)
      newCommentText.value = ''
      commentIsInternal.value = false
      const idx = tickets.value.findIndex(item => item.id === activeTicket.value!.id)
      if (idx !== -1 && tickets.value[idx].comments_count !== undefined) {
        tickets.value[idx].comments_count!++
      }
    } else {
      const comment: Comment = {
        id: Math.random().toString(),
        ticket_id: activeTicket.value.id,
        author_name: 'Store Staff',
        comment_text: text,
        is_internal_note: isInternal,
        created_at: new Date().toISOString(),
      }
      if (!commentsMap.value[activeTicket.value.id]) {
        commentsMap.value[activeTicket.value.id] = []
      }
      commentsMap.value[activeTicket.value.id].push(comment)
      newCommentText.value = ''
      commentIsInternal.value = false
    }
  } catch (err) {
    console.error('Failed to post comment', err)
  } finally {
    isPostingComment.value = false
  }
}

const fetchChannels = async () => {
  isLoadingChannels.value = true
  try {
    const res = await api.get<Channel[]>('/support/channels')
    if (res.success && Array.isArray(res.data) && res.data.length > 0) {
      channels.value = res.data
      if (!selectedChannel.value || !channels.value.find(c => c.id === selectedChannel.value?.id)) {
        selectedChannel.value = channels.value[0]
      }
    }
  } catch (err) {
    console.error('Failed to fetch channels', err)
  } finally {
    isLoadingChannels.value = false
  }
}

const fetchChannelMessages = async (channelId: string) => {
  isLoadingMessages.value = true
  try {
    const res = await api.get<Message[]>(`/support/channels/${channelId}/messages`)
    if (res.success && Array.isArray(res.data) && res.data.length > 0) {
      messagesMap.value[channelId] = res.data
    }
  } catch (err) {
    console.error('Failed to fetch channel messages', err)
  } finally {
    isLoadingMessages.value = false
  }
}

const selectChannel = (c: Channel) => {
  selectedChannel.value = c
  c.unread_count = 0
  fetchChannelMessages(c.id)
}

const sendChatMessage = async () => {
  if (!chatInput.value.trim() || !selectedChannel.value) return
  isSendingMessage.value = true
  const text = chatInput.value.trim()
  try {
    const payload = {
      message_text: text,
      sender_name: 'Store Staff',
      sender_role: 'Cashier / Staff',
    }
    const res = await api.post<Message>(`/support/channels/${selectedChannel.value.id}/messages`, payload)
    if (res.success && res.data) {
      if (!messagesMap.value[selectedChannel.value.id]) {
        messagesMap.value[selectedChannel.value.id] = []
      }
      messagesMap.value[selectedChannel.value.id].push(res.data)
      chatInput.value = ''
    } else {
      const msg: Message = {
        id: Math.random().toString(),
        channel_id: selectedChannel.value.id,
        sender_name: 'Store Staff',
        sender_role: 'Cashier / Staff',
        message_text: text,
        created_at: new Date().toISOString(),
      }
      if (!messagesMap.value[selectedChannel.value.id]) {
        messagesMap.value[selectedChannel.value.id] = []
      }
      messagesMap.value[selectedChannel.value.id].push(msg)
      chatInput.value = ''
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
  fetchChannels().then(() => {
    if (selectedChannel.value) {
      fetchChannelMessages(selectedChannel.value.id)
    }
  })
})
</script>

