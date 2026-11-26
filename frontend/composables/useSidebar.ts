export function useSidebar() {
  const isCollapsed = useState<boolean>('sidebar:isCollapsed', () => false)
  const isMobileOpen = useState<boolean>('sidebar:isMobileOpen', () => false)

  function toggleCollapse() {
    isCollapsed.value = !isCollapsed.value
  }

  function setCollapsed(val: boolean) {
    isCollapsed.value = val
  }

  function toggleMobile() {
    isMobileOpen.value = !isMobileOpen.value
  }

  function closeMobile() {
    isMobileOpen.value = false
  }

  function openMobile() {
    isMobileOpen.value = true
  }

  return {
    isCollapsed,
    isMobileOpen,
    toggleCollapse,
    setCollapsed,
    toggleMobile,
    closeMobile,
    openMobile,
  }
}
