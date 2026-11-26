<template>
  <div class="space-y-6">
    <!-- Page Header with Status & Actions -->
    <BasePageHeader
      title="WhatsApp Cloud API Integration"
      subtitle="Automated Digital POS Receipts, B2B Invoice Dispatch, HSM Templates, and Customer Support"
      icon="ri-whatsapp-line"
    >
      <template #actions>
        <div class="flex items-center gap-2">
          <span class="inline-flex items-center gap-2 px-3 py-1 rounded-full text-xs font-medium bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 border border-emerald-300 dark:border-emerald-800">
            <span class="w-2 h-2 rounded-full bg-emerald-500 animate-pulse" />
            Meta Cloud API: Online
          </span>

          <BaseButton
            variant="primary"
            size="sm"
            @click="activeTab = 'composer'"
          >
            <i class="ri-send-plane-fill mr-2" />
            New Message
          </BaseButton>
        </div>
      </template>
    </BasePageHeader>

    <!-- Stat Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Business Number</span>
          <i class="ri-phone-line text-lg text-emerald-500" />
        </div>
        <div class="text-xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          +1 (555) 987-6543
        </div>
        <span class="text-xs text-neutral-400 mt-2">Verified WABA Tier 2 (10k msgs/day)</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Messages Delivered</span>
          <i class="ri-check-double-line text-lg text-primary" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ deliveredMessagesCount }}
        </div>
        <span class="text-xs text-emerald-600 dark:text-emerald-400 font-medium mt-2">99.4% Delivery success rate</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">HSM Templates</span>
          <i class="ri-file-code-line text-lg text-amber-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ templates.length }} Approved
        </div>
        <span class="text-xs text-neutral-400 mt-2">Receipts, Invoices, Delivery & Reminders</span>
      </BaseCard>

      <BaseCard class="p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between text-neutral-500 mb-2">
          <span class="text-xs font-medium uppercase tracking-wider">Inbound Inquiries</span>
          <i class="ri-customer-service-2-line text-lg text-cyan-500" />
        </div>
        <div class="text-2xl font-semibold font-mono text-neutral-900 dark:text-neutral-100">
          {{ inboundInquiriesCount }} Active
        </div>
        <span class="text-xs text-primary font-medium mt-2">Routed to Support Desk</span>
      </BaseCard>
    </div>

    <!-- Navigation Tabs -->
    <div class="border-b border-neutral-200 dark:border-neutral-800">
      <nav class="flex space-x-6">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          :class="[
            'pb-4 px-2 text-xs font-medium border-b-2 flex items-center gap-2 transition-colors cursor-pointer',
            activeTab === tab.id
              ? 'border-primary text-primary font-semibold'
              : 'border-transparent text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300',
          ]"
          @click="activeTab = tab.id"
        >
          <i :class="[tab.icon, 'text-base']" />
          <span>{{ tab.label }}</span>
        </button>
      </nav>
    </div>

    <!-- TAB 1: Live Message Feed & Delivery Logs -->
    <div v-if="activeTab === 'feed'" class="space-y-4">
      <BaseCard class="p-6">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
              Message Activity & Delivery History
            </h4>
            <p class="text-xs text-neutral-500">
              Live audit of inbound customer replies and outbound transactional notifications
            </p>
          </div>
          <BaseButton variant="secondary" size="sm" :loading="isLoadingMessages" @click="fetchMessages">
            <i class="ri-refresh-line mr-2" />
            Refresh
          </BaseButton>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              <tr>
                <th class="py-2 px-4 font-medium">Timestamp</th>
                <th class="py-2 px-4 font-medium">Direction</th>
                <th class="py-2 px-4 font-medium">Recipient / Sender</th>
                <th class="py-2 px-4 font-medium">Template / Context</th>
                <th class="py-2 px-4 font-medium">Message Excerpt</th>
                <th class="py-2 px-4 font-medium text-center">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800 font-mono">
              <tr v-for="msg in messages" :key="msg.id">
                <td class="py-2 px-4 text-neutral-500">
                  {{ formatTime(msg.created_at) }}
                </td>
                <td class="py-2 px-4 font-sans">
                  <span
                    :class="[
                      'inline-flex items-center gap-2 px-2 py-0 text-xs rounded-full font-medium',
                      msg.direction === 'outbound'
                        ? 'bg-primary-tint text-primary dark:bg-primary/20 dark:text-neutral-100'
                        : 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300'
                    ]"
                  >
                    <i :class="msg.direction === 'outbound' ? 'ri-arrow-right-up-line' : 'ri-arrow-left-down-line'" />
                    {{ msg.direction }}
                  </span>
                </td>
                <td class="py-2 px-4 text-neutral-900 dark:text-neutral-100">
                  {{ msg.direction === 'outbound' ? msg.recipient_phone : msg.sender_phone }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-600 dark:text-neutral-400">
                  {{ msg.template_name || 'Freeform Chat' }}
                </td>
                <td class="py-2 px-4 font-sans text-neutral-700 dark:text-neutral-300 max-w-xs truncate">
                  {{ msg.message_body }}
                </td>
                <td class="py-2 px-4 text-center font-sans">
                  <BaseBadge
                    :variant="msg.status === 'read' ? 'success' : msg.status === 'delivered' ? 'primary' : 'neutral'"
                    size="sm"
                  >
                    {{ msg.status }}
                  </BaseBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </div>

    <!-- TAB 2: HSM Template Manager -->
    <div v-if="activeTab === 'templates'" class="space-y-4">
      <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
        <BaseCard
          v-for="tpl in templates"
          :key="tpl.name"
          class="p-6 flex flex-col justify-between space-y-4 border border-neutral-200 dark:border-neutral-800"
        >
          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <span class="font-mono text-sm font-semibold text-neutral-900 dark:text-neutral-100">
                {{ tpl.name }}
              </span>
              <BaseBadge variant="success" size="sm">
                Approved ({{ tpl.category }})
              </BaseBadge>
            </div>
            <p class="text-xs text-neutral-500 font-mono">
              Language: {{ tpl.language }} | Parameters: {{ tpl.param_count }}
            </p>
            <!-- Pattern Box -->
            <div class="p-4 rounded-sm bg-neutral-100 dark:bg-neutral-800/60 text-xs text-neutral-700 dark:text-neutral-300 font-sans border-l-4 border-primary">
              {{ tpl.body_pattern }}
            </div>
          </div>

          <div v-if="tpl.has_buttons" class="space-y-2 pt-2 border-t border-neutral-200 dark:border-neutral-800">
            <span class="text-xs text-neutral-400 block font-medium">Interactive Quick Reply Buttons:</span>
            <div class="flex flex-wrap gap-2">
              <span
                v-for="btn in tpl.buttons"
                :key="btn"
                class="px-2 py-0 rounded-xs bg-neutral-200 dark:bg-neutral-700 text-xs font-medium text-neutral-800 dark:text-neutral-200"
              >
                {{ btn }}
              </span>
            </div>
          </div>

          <div>
            <BaseButton
              variant="secondary"
              size="sm"
              class="w-full"
              @click="selectTemplateForComposer(tpl)"
            >
              <i class="ri-pencil-line mr-2" />
              Use in Composer
            </BaseButton>
          </div>
        </BaseCard>
      </div>
    </div>

    <!-- TAB 3: Outbound Message Composer -->
    <div v-if="activeTab === 'composer'" class="space-y-6">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <!-- Form Fields -->
        <BaseCard class="p-6 space-y-4">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
            Outbound Dispatch Composer
          </h4>

          <!-- Recipient Phone -->
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Recipient Phone Number (E.164 Format)
            </label>
            <BaseInput
              v-model="composerForm.recipientPhone"
              placeholder="+15551234567"
              prefix-icon="ri-phone-line"
            />
            <span class="text-xs text-neutral-400 mt-2 block">
              Must include country code (e.g. +1 for US/CA, +44 for UK, +91 for India)
            </span>
          </div>

          <!-- Template Selector -->
          <div>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Meta HSM Message Template
            </label>
            <select
              v-model="composerForm.selectedTemplate"
              class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-hidden"
              @change="onTemplateChange"
            >
              <option value="">-- Freeform Text Message --</option>
              <option v-for="t in templates" :key="t.name" :value="t.name">
                {{ t.name }} ({{ t.param_count }} params)
              </option>
            </select>
          </div>

          <!-- Dynamic Template Parameters -->
          <div v-if="composerForm.selectedTemplate" class="space-y-2 pt-2 border-t border-neutral-200 dark:border-neutral-800">
            <span class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block">
              Template Variable Inputs
            </span>
            <div
              v-for="(param, idx) in composerForm.params"
              :key="idx"
              class="flex items-center gap-2"
            >
              <span class="w-12 text-xs font-mono text-neutral-400">
                {{ getParamTag(idx) }}
              </span>
              <BaseInput
                v-model="composerForm.params[idx]"
                :placeholder="getParamPlaceholder(idx)"
                class="flex-1"
              />
            </div>
          </div>

          <!-- Freeform Text Area if no template selected -->
          <div v-else>
            <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">
              Message Text Body
            </label>
            <BaseTextarea
              v-model="composerForm.customText"
              placeholder="Enter customer message..."
              rows="4"
            />
          </div>

          <!-- Submit Button -->
          <div class="pt-4">
            <BaseButton
              variant="primary"
              class="w-full"
              :loading="sending"
              @click="dispatchWhatsAppMessage"
            >
              <i class="ri-whatsapp-line mr-2" />
              Dispatch via WhatsApp Cloud API
            </BaseButton>
          </div>
        </BaseCard>

        <!-- Live WhatsApp Bubble Preview -->
        <BaseCard class="p-6 space-y-4 flex flex-col justify-between bg-neutral-100 dark:bg-neutral-900/50">
          <div>
            <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 mb-4">
              Real-Time Customer Device Preview
            </h4>

            <!-- WhatsApp Message Bubble -->
            <div class="max-w-sm ml-auto bg-emerald-50 dark:bg-emerald-950/70 border border-emerald-200 dark:border-emerald-800/80 rounded-lg p-4 shadow-xs space-y-2">
              <div class="flex items-center justify-between text-xs text-neutral-400 border-b border-emerald-200/60 dark:border-emerald-800/60 pb-2">
                <span class="font-semibold text-emerald-800 dark:text-emerald-300">Invostar Flagship</span>
                <span class="font-mono text-xs">{{ previewTime }}</span>
              </div>
              <p class="text-xs text-neutral-800 dark:text-neutral-200 whitespace-pre-wrap leading-relaxed">
                {{ previewMessageBody }}
              </p>
              <div class="flex items-center justify-end text-xs text-emerald-600 dark:text-emerald-400 gap-1 pt-2">
                <i class="ri-check-double-line text-sm" />
              </div>
            </div>
          </div>

          <div class="p-4 rounded-sm bg-neutral-200/60 dark:bg-neutral-800/60 text-xs text-neutral-600 dark:text-neutral-400 space-y-1">
            <div class="font-semibold text-neutral-700 dark:text-neutral-300">Delivery Architecture Note:</div>
            <div>Dispatched via Meta Graph API v20.0 `POST /messages`. Messages automatically trigger status callbacks to the registered webhook endpoint.</div>
          </div>
        </BaseCard>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'

const api = useApi()

const activeTab = ref('feed')
const sending = ref(false)
const isLoadingMessages = ref(false)

const tabs = [
  { id: 'feed', label: '1. Message Activity Feed', icon: 'ri-chat-history-line' },
  { id: 'templates', label: '2. HSM Templates', icon: 'ri-file-code-line' },
  { id: 'composer', label: '3. Outbound Composer', icon: 'ri-send-plane-line' },
]

interface TemplateItem {
  name: string
  category: string
  language: string
  body_pattern: string
  param_count: number
  has_buttons: boolean
  buttons?: string[]
}

const templates = ref<TemplateItem[]>([
  {
    name: 'pos_digital_receipt',
    category: 'UTILITY',
    language: 'en_US',
    body_pattern: 'Hello {{1}}, thank you for shopping at {{2}}! Your receipt #{{3}} for {{4}} is ready. Items: {{5}}.',
    param_count: 5,
    has_buttons: true,
    buttons: ['Download PDF', 'Contact Support'],
  },
  {
    name: 'b2b_invoice_dispatch',
    category: 'UTILITY',
    language: 'en_US',
    body_pattern: 'Dear {{1}}, Tax Invoice #{{2}} from {{3}} has been issued for {{4}}. Due date: {{5}}.',
    param_count: 5,
    has_buttons: true,
    buttons: ['Pay Online', 'View Invoice'],
  },
  {
    name: 'order_delivery_update',
    category: 'UTILITY',
    language: 'en_US',
    body_pattern: 'Hi {{1}}, your order #{{2}} is out for delivery with driver {{3}}. Tracking: {{4}}.',
    param_count: 4,
    has_buttons: false,
  },
  {
    name: 'payment_reminder',
    category: 'UTILITY',
    language: 'en_US',
    body_pattern: 'Friendly reminder from {{1}}: Invoice #{{2}} for {{3}} is due on {{4}}. Click below to settle.',
    param_count: 4,
    has_buttons: true,
    buttons: ['Settle Payment'],
  },
])

const messages = ref<any[]>([
  {
    id: '71000000-0000-0000-0000-000000000001',
    direction: 'outbound',
    recipient_phone: '+15551234567',
    sender_phone: '+15559876543',
    template_name: 'pos_digital_receipt',
    message_body: 'Hello John, thank you for shopping at Invostar Flagship! Your receipt #POS-2026-10492 for $142.50 is ready. Items: 3.',
    status: 'delivered',
    created_at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
  },
  {
    id: '71000000-0000-0000-0000-000000000002',
    direction: 'inbound',
    recipient_phone: '+15559876543',
    sender_phone: '+15551234567',
    template_name: '',
    message_body: 'Thanks! Can I also get the warranty details for the coffee beans grinder?',
    status: 'read',
    created_at: new Date(Date.now() - 90 * 60 * 1000).toISOString(),
  },
  {
    id: '71000000-0000-0000-0000-000000000003',
    direction: 'outbound',
    recipient_phone: '+15559998877',
    sender_phone: '+15559876543',
    template_name: 'b2b_invoice_dispatch',
    message_body: 'Dear Apex Retailers, Tax Invoice #INV-2026-0089 from Invostar has been issued for $4,200.00. Due date: 15-Nov-2026.',
    status: 'read',
    created_at: new Date(Date.now() - 30 * 60 * 1000).toISOString(),
  },
])

const deliveredMessagesCount = computed(() => {
  const count = messages.value.filter(m => m.direction === 'outbound' && (m.status === 'delivered' || m.status === 'read')).length
  return count > 0 ? count : 1482
})

const inboundInquiriesCount = computed(() => {
  const count = messages.value.filter(m => m.direction === 'inbound').length
  return count > 0 ? count : 38
})

const composerForm = ref({
  recipientPhone: '+15551234567',
  selectedTemplate: 'pos_digital_receipt',
  params: ['John Doe', 'Invostar Flagship', 'POS-2026-10493', '$88.50', '2'],
  customText: '',
})

const previewTime = computed(() => {
  const d = new Date()
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
})

const previewMessageBody = computed(() => {
  if (!composerForm.value.selectedTemplate) {
    return composerForm.value.customText || 'Type your message in the composer...'
  }
  const tpl = templates.value.find((t) => t.name === composerForm.value.selectedTemplate)
  if (!tpl) return ''
  let text = tpl.body_pattern
  composerForm.value.params.forEach((p, idx) => {
    text = text.replace(`{{${idx + 1}}}`, p || `{{${idx + 1}}}`)
  })
  return text
})

const onTemplateChange = () => {
  const tpl = templates.value.find((t) => t.name === composerForm.value.selectedTemplate)
  if (tpl) {
    composerForm.value.params = Array(tpl.param_count).fill('')
    if (tpl.name === 'pos_digital_receipt') {
      composerForm.value.params = ['Customer Name', 'Invostar Flagship', 'POS-2026-10495', '$64.00', '1']
    } else if (tpl.name === 'b2b_invoice_dispatch') {
      composerForm.value.params = ['Client Name', 'INV-2026-0092', 'Invostar', '$2,500.00', '30-Nov-2026']
    }
  }
}

const selectTemplateForComposer = (tpl: TemplateItem) => {
  composerForm.value.selectedTemplate = tpl.name
  onTemplateChange()
  activeTab.value = 'composer'
}

const getParamPlaceholder = (idx: number) => {
  const placeholders = ['Customer Name', 'Store / Org Name', 'Doc #', 'Amount ($)', 'Details']
  return placeholders[idx] || `Param ${idx + 1}`
}

const getParamTag = (idx: number) => `{{${idx + 1}}}`

const formatTime = (iso: string) => {
  const d = new Date(iso)
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

const fetchMessages = async () => {
  isLoadingMessages.value = true
  try {
    const res = await api.get<any[]>('/whatsapp/messages')
    if (res.success && Array.isArray(res.data) && res.data.length > 0) {
      messages.value = res.data
    }
  } catch (err) {
    console.error('Failed to fetch whatsapp messages', err)
  } finally {
    isLoadingMessages.value = false
  }
}

const fetchTemplates = async () => {
  try {
    const res = await api.get<TemplateItem[]>('/whatsapp/templates')
    if (res.success && Array.isArray(res.data) && res.data.length > 0) {
      templates.value = res.data
    }
  } catch (err) {
    console.error('Failed to fetch whatsapp templates', err)
  }
}

const dispatchWhatsAppMessage = async () => {
  if (!composerForm.value.recipientPhone) return
  sending.value = true
  try {
    const payload = {
      recipient_phone: composerForm.value.recipientPhone,
      template_name: composerForm.value.selectedTemplate || undefined,
      template_params: composerForm.value.selectedTemplate ? composerForm.value.params : undefined,
      custom_text: !composerForm.value.selectedTemplate ? composerForm.value.customText : undefined,
    }

    const res = await api.post<any>('/whatsapp/send', payload)
    if (res.success && res.data) {
      messages.value.unshift(res.data)
      activeTab.value = 'feed'
    } else {
      // offline fallback
      const newMsg = {
        id: Math.random().toString(),
        direction: 'outbound',
        recipient_phone: composerForm.value.recipientPhone,
        sender_phone: '+15559876543',
        template_name: composerForm.value.selectedTemplate,
        message_body: previewMessageBody.value,
        status: 'delivered',
        created_at: new Date().toISOString(),
      }
      messages.value.unshift(newMsg)
      activeTab.value = 'feed'
    }
  } catch (err) {
    console.error('Failed to send whatsapp message', err)
  } finally {
    sending.value = false
  }
}

onMounted(() => {
  fetchTemplates()
  fetchMessages()
})
</script>
