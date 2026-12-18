<template>
  <BaseDrawer
    :model-value="modelValue"
    title="New Support Ticket"
    subtitle="Log an operational escalation or customer inquiry"
    size="lg"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="space-y-4">
      <div>
        <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Ticket Title</label>
        <BaseInput v-model="form.title" placeholder="e.g. Barcode Scanner Not Reading Code 128" />
      </div>

      <div class="grid grid-cols-2 gap-4">
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Category</label>
          <select v-model="form.category" class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option v-for="c in TICKET_CATEGORIES" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Priority & SLA</label>
          <select v-model="form.priority" class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
            <option value="urgent">Urgent (30 min SLA)</option>
            <option value="high">High (2 hr SLA)</option>
            <option value="medium">Medium (8 hr SLA)</option>
            <option value="low">Low (24 hr SLA)</option>
          </select>
        </div>
      </div>

      <div>
        <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Assign To (optional)</label>
        <select v-model="form.assigned_user_id" class="w-full text-xs rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-neutral-900 dark:text-neutral-100 px-2 py-2 focus:border-primary focus:outline-none">
          <option value="">Unassigned</option>
          <option v-for="a in assignees" :key="a.id" :value="a.id">{{ a.full_name }}</option>
        </select>
      </div>

      <div>
        <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Detailed Issue Description</label>
        <BaseTextarea
          v-model="form.description"
          placeholder="Explain root cause, affected register, or customer details..."
          rows="4"
        />
      </div>

      <p v-if="error" class="text-xs text-rose-600 dark:text-rose-400">{{ error }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" size="sm" @click="emit('update:modelValue', false)">Cancel</BaseButton>
      <BaseButton variant="primary" size="sm" :loading="submitting" @click="submit">Create Ticket</BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { TICKET_CATEGORIES, type Assignee } from '~/utils/supportTypes'

const props = defineProps<{
  modelValue: boolean
  assignees: Assignee[]
  submitting?: boolean
  error?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submit', payload: { title: string; description: string; category: string; priority: string; assigned_user_id?: string }): void
}>()

const blank = () => ({ title: '', description: '', category: 'pos_hardware', priority: 'medium', assigned_user_id: '' })
const form = ref(blank())

watch(() => props.modelValue, (open) => {
  if (open) form.value = blank()
})

function submit() {
  const f = form.value
  if (!f.title.trim() || !f.description.trim()) return
  emit('submit', {
    title: f.title.trim(),
    description: f.description.trim(),
    category: f.category,
    priority: f.priority,
    ...(f.assigned_user_id ? { assigned_user_id: f.assigned_user_id } : {}),
  })
}
</script>
