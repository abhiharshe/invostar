<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="`Ticket ${ticket?.ticket_number || ''}`"
    subtitle="Details, assignment and conversation"
    size="xl"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div v-if="ticket" class="space-y-6">
      <div class="p-4 rounded-sm bg-neutral-50 dark:bg-neutral-900/40 border border-neutral-200 dark:border-neutral-800 space-y-2">
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ ticket.title }}</h4>
          <BaseBadge :variant="ticket.priority === 'urgent' ? 'danger' : ticket.priority === 'high' ? 'warning' : 'neutral'" size="sm">
            {{ ticket.priority.toUpperCase() }}
          </BaseBadge>
        </div>
        <p class="text-xs text-neutral-600 dark:text-neutral-400">{{ ticket.description }}</p>
        <div class="flex flex-wrap items-center gap-4 text-xs text-neutral-500 pt-2 border-t border-neutral-200 dark:border-neutral-800">
          <span>Reporter: <strong>{{ ticket.reporter_name || 'N/A' }}</strong></span>
          <span>SLA Target: <strong class="font-mono">{{ formatDateTime(ticket.sla_due_at) }}</strong></span>
        </div>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Assigned To</label>
          <select
            :value="ticket.assigned_user_id || ''"
            :disabled="busy"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none"
            @change="onAssign($event)"
          >
            <option value="">Unassigned</option>
            <option v-for="a in assignees" :key="a.id" :value="a.id">{{ a.full_name }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Status</label>
          <select
            :value="ticket.status"
            :disabled="busy"
            class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none"
            @change="onStatus($event)"
          >
            <option v-for="s in TICKET_STATUSES" :key="s.value" :value="s.value">{{ s.label }}</option>
          </select>
        </div>
      </div>
      <p v-if="error" class="text-xs text-rose-600 dark:text-rose-400">{{ error }}</p>

      <div class="space-y-4">
        <h5 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Conversation & Internal Notes</h5>
        <div class="space-y-3 max-h-72 overflow-y-auto pr-2">
          <p v-if="!comments.length" class="text-xs text-neutral-500">No comments yet.</p>
          <div
            v-for="c in comments"
            :key="c.id"
            :class="[
              'p-3 rounded-md text-xs space-y-1',
              c.is_internal_note
                ? 'bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800'
                : 'bg-neutral-100 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-700',
            ]"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ c.author_name }}</span>
              <span v-if="c.is_internal_note" class="px-2 py-0 text-xs rounded-xs bg-amber-200 text-amber-900 dark:bg-amber-900 dark:text-amber-200 font-medium">
                Internal Note
              </span>
              <span class="text-neutral-400 font-mono text-xs">{{ formatDateTime(c.created_at) }}</span>
            </div>
            <p class="text-neutral-800 dark:text-neutral-200 leading-relaxed">{{ c.comment_text }}</p>
          </div>
        </div>

        <div class="space-y-2 pt-2 border-t border-neutral-200 dark:border-neutral-800">
          <div class="flex items-center justify-between">
            <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300">Post Response</label>
            <label class="flex items-center gap-2 text-xs text-amber-700 dark:text-amber-300 font-medium cursor-pointer">
              <input v-model="isInternal" type="checkbox" class="rounded-xs text-primary focus:ring-primary cursor-pointer">
              Private Internal Staff Note
            </label>
          </div>
          <BaseTextarea
            v-model="text"
            :placeholder="isInternal ? 'Add private note for store staff only...' : 'Send public reply to ticket reporter...'"
            rows="3"
          />
          <div class="flex justify-end">
            <BaseButton variant="primary" size="sm" :loading="posting" @click="postComment">
              <i class="ri-chat-forward-line mr-2" />
              Post {{ isInternal ? 'Internal Note' : 'Reply' }}
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="secondary" size="sm" @click="emit('update:modelValue', false)">Close</BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { TICKET_STATUSES, type Assignee, type Ticket, type TicketComment } from '~/utils/supportTypes'

defineProps<{
  modelValue: boolean
  ticket: Ticket | null
  comments: TicketComment[]
  assignees: Assignee[]
  busy?: boolean
  posting?: boolean
  error?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'assign', userId: string | null): void
  (e: 'status', status: string): void
  (e: 'comment', payload: { text: string; internal: boolean }): void
}>()

const text = ref('')
const isInternal = ref(false)

const onAssign = (e: Event) => emit('assign', (e.target as HTMLSelectElement).value || null)
const onStatus = (e: Event) => emit('status', (e.target as HTMLSelectElement).value)

function postComment() {
  if (!text.value.trim()) return
  emit('comment', { text: text.value.trim(), internal: isInternal.value })
  text.value = ''
  isInternal.value = false
}

const formatDateTime = (iso: string) =>
  new Date(iso).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
</script>
