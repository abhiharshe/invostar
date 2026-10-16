<template>
  <div class="inline-flex items-center gap-2">
    <!-- View / Show Action -->
    <button
      v-if="showView"
      type="button"
      title="View Details"
      class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors"
      @click="$emit('view')"
    >
      <i class="ri-eye-line text-base" />
    </button>

    <!-- Edit Action -->
    <button
      v-if="showEdit"
      type="button"
      title="Edit"
      class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors"
      @click="$emit('edit')"
    >
      <i class="ri-edit-line text-base" />
    </button>

    <!-- Print Action -->
    <button
      v-if="showPrint"
      type="button"
      title="Print"
      class="p-2 text-neutral-500 hover:text-primary hover:bg-neutral-100 dark:text-neutral-400 dark:hover:text-neutral-100 dark:hover:bg-neutral-800 rounded-md transition-colors"
      @click="$emit('print')"
    >
      <i class="ri-printer-line text-base" />
    </button>

    <!-- Delete Action (Triggers Confirm Dialog) -->
    <button
      v-if="showDelete"
      type="button"
      title="Delete"
      class="p-2 text-neutral-500 hover:text-rose-600 hover:bg-rose-50 dark:text-neutral-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/30 rounded-md transition-colors"
      @click="isConfirmOpen = true"
    >
      <i class="ri-delete-bin-line text-base" />
    </button>

    <!-- Extra Actions consolidated into 3-dots Dropdown -->
    <BaseDropdown
      v-if="extraActions.length > 0"
      :items="extraActions"
      align="right"
    />

    <!-- Delete Confirmation Dialog -->
    <BaseConfirmDialog
      v-model="isConfirmOpen"
      :title="confirmTitle"
      :message="confirmMessage"
      variant="danger"
      @confirm="handleConfirmDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import BaseDropdown, { type DropdownItem } from './BaseDropdown.vue'
import BaseConfirmDialog from './BaseConfirmDialog.vue'

interface Props {
  showView?: boolean
  showEdit?: boolean
  showPrint?: boolean
  showDelete?: boolean
  confirmTitle?: string
  confirmMessage?: string
  extraActions?: DropdownItem[]
}

withDefaults(defineProps<Props>(), {
  showView: true,
  showEdit: true,
  showPrint: false,
  showDelete: true,
  confirmTitle: 'Confirm Deletion',
  confirmMessage: 'Are you sure you want to delete this record? This action cannot be undone.',
  extraActions: () => [],
})

const emit = defineEmits<{
  (e: 'view'): void
  (e: 'edit'): void
  (e: 'print'): void
  (e: 'delete'): void
}>()

const isConfirmOpen = ref(false)

function handleConfirmDelete() {
  isConfirmOpen.value = false
  emit('delete')
}
</script>

