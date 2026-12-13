import { ref } from 'vue'

export type ToastKind = 'success' | 'warning'

export interface Toast {
  id: number
  kind: ToastKind
  message: string
}

const TOAST_MS = 4000

// Shared by every caller. Toasts are only raised by events in the browser, never during SSR.
const toasts = ref<Toast[]>([])
let nextId = 0

/** Short notices for successes and background events. Form errors stay inline by the form. */
export function useToast() {
  function dismiss(id: number): void {
    toasts.value = toasts.value.filter(t => t.id !== id)
  }

  function show(kind: ToastKind, message: string): void {
    const id = ++nextId
    toasts.value.push({ id, kind, message })
    setTimeout(() => dismiss(id), TOAST_MS)
  }

  return {
    toasts,
    dismiss,
    success: (message: string) => show('success', message),
    warning: (message: string) => show('warning', message),
  }
}
