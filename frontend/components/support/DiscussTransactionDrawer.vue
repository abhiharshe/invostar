<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="title ? `Discuss: ${title}` : 'Discuss Transaction'"
    subtitle="Contextual internal team thread linked to this transaction"
    size="lg"
    @update:model-value="(v: boolean) => $emit('update:modelValue', v)"
  >
    <div v-if="loading" class="p-4 space-y-4 animate-pulse">
      <div class="h-6 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-1/3" />
      <div class="h-32 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
    </div>

    <div v-else class="flex flex-col justify-between h-full min-h-[380px] space-y-4 text-xs">
      <p v-if="error" role="alert" class="text-xs text-status-danger">{{ error }}</p>

      <div class="space-y-4 max-h-96 overflow-y-auto pr-2">
        <p v-if="messages.length === 0" class="text-center text-neutral-400 py-8">
          No messages in this transaction thread yet. Start the discussion below.
        </p>
        <div v-for="msg in messages" :key="msg.id" class="space-y-1">
          <div class="flex items-center gap-2">
            <span class="font-semibold text-neutral-900 dark:text-neutral-100">{{ msg.sender_name }}</span>
            <span class="px-2 py-0 rounded-xs bg-neutral-100 dark:bg-neutral-800 text-neutral-500 font-mono">{{ msg.sender_role }}</span>
            <span class="text-neutral-400 font-mono ml-auto">{{ formatTime(msg.created_at) }}</span>
          </div>
          <div class="p-3 rounded-md bg-neutral-100 dark:bg-neutral-800/60 text-neutral-800 dark:text-neutral-200 leading-relaxed">
            {{ msg.message_text }}
          </div>
        </div>
      </div>

      <div class="pt-4 border-t border-neutral-200 dark:border-neutral-800 space-y-2">
        <div v-if="channelId && (typingUsers[channelId]?.length || 0) > 0" class="text-xs text-primary italic">
          Teammate is typing...
        </div>
        <div class="flex items-center gap-2">
          <BaseInput
            v-model="draft"
            placeholder="Write a note about this transaction..."
            class="flex-1"
            @input="onInput"
            @keyup.enter="send"
          />
          <BaseButton variant="primary" size="sm" :loading="sending" :disabled="!draft.trim() || !channelId" @click="send">
            <i class="ri-send-plane-fill mr-2" />
            Send
          </BaseButton>
        </div>
      </div>
    </div>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useChatStore } from '~/stores/chat'
import { useAuthStore } from '~/stores/auth'

const props = defineProps<{
  modelValue: boolean
  referenceType: 'invoice' | 'stock_transfer' | 'pos_order'
  referenceId: string
  title: string
}>()

defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const chatStore = useChatStore()
const authStore = useAuthStore()
const { messagesMap, typingUsers } = storeToRefs(chatStore)

const channelId = ref<string | null>(null)
const loading = ref(false)
const sending = ref(false)
const error = ref('')
const draft = ref('')
let typingTimer: ReturnType<typeof setTimeout> | undefined

const messages = computed(() => (channelId.value ? (messagesMap.value[channelId.value] || []) : []))

watch(() => [props.modelValue, props.referenceId], async ([open, refId]) => {
  if (!open || !refId) return
  error.value = ''
  loading.value = true
  try {
    if (authStore.accessToken) {
      chatStore.connectWS(authStore.accessToken)
    }
    const res = await chatStore.createChannel({
      channel_type: 'transaction',
      reference_type: props.referenceType,
      reference_id: refId,
      name: `Thread: ${props.title || refId}`,
    })
    if (!res.success || !res.data) {
      error.value = res.error?.message || 'Could not open transaction thread'
      return
    }
    channelId.value = res.data.id
    await chatStore.fetchMessages(res.data.id)
  } finally {
    loading.value = false
  }
})

function onInput() {
  if (!channelId.value) return
  chatStore.sendTyping(channelId.value, true)
  clearTimeout(typingTimer)
  typingTimer = setTimeout(() => {
    if (channelId.value) chatStore.sendTyping(channelId.value, false)
  }, 1500)
}

async function send() {
  if (!channelId.value || !draft.value.trim()) return
  sending.value = true
  try {
    const res = await chatStore.sendMessage(channelId.value, draft.value.trim())
    if (!res.success) {
      error.value = res.error?.message || 'Failed to send message'
      return
    }
    draft.value = ''
  } finally {
    sending.value = false
  }
}

function formatTime(iso: string) {
  return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}
</script>
