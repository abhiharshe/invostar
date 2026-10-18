export interface KeyShortcut {
  key: string
  ctrlOrCmd?: boolean
  alt?: boolean
  shift?: boolean
  description: string
  action: () => void
}

export function useKeybindings(initialShortcuts?: KeyShortcut[]) {
  const shortcuts = ref<KeyShortcut[]>(initialShortcuts ? [...initialShortcuts] : [])

  function registerShortcut(shortcut: KeyShortcut) {
    shortcuts.value.push(shortcut)
  }

  function registerShortcuts(items: KeyShortcut[]) {
    shortcuts.value.push(...items)
  }

  function handleKeyDown(e: KeyboardEvent) {
    const isMac = typeof navigator !== 'undefined' && /Mac|iPod|iPhone|iPad/.test(navigator.userAgent)
    const cmdOrCtrl = isMac ? e.metaKey : e.ctrlKey

    for (const s of shortcuts.value) {
      const keyMatch = e.key.toLowerCase() === s.key.toLowerCase() || e.code.toLowerCase() === s.key.toLowerCase()
      const ctrlMatch = s.ctrlOrCmd ? cmdOrCtrl : !e.metaKey && !e.ctrlKey
      const altMatch = s.alt ? e.altKey : !e.altKey
      const shiftMatch = s.shift ? e.shiftKey : !e.shiftKey

      if (keyMatch && ctrlMatch && altMatch && shiftMatch) {
        e.preventDefault()
        s.action()
        return
      }
    }
  }

  onMounted(() => {
    if (typeof window !== 'undefined') {
      window.addEventListener('keydown', handleKeyDown)
    }
  })

  onUnmounted(() => {
    if (typeof window !== 'undefined') {
      window.removeEventListener('keydown', handleKeyDown)
    }
  })

  return {
    shortcuts,
    registerShortcut,
    registerShortcuts,
  }
}

