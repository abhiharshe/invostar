import { useColorMode } from '#imports'
import { modeToApply, type ColorMode, type ModeSource } from '~/utils/theme'

const SOURCE_KEY = 'invostar-color-mode-source'

/** Light/dark preference, remembering whether this browser's user or the organization set it. */
export function useThemeMode() {
  const colorMode = useColorMode()

  function chooseMode(mode: ColorMode): void {
    colorMode.preference = mode
    localStorage.setItem(SOURCE_KEY, 'user')
  }

  function applyOrgDefault(orgDefault: string): void {
    const source = localStorage.getItem(SOURCE_KEY) as ModeSource
    const mode = modeToApply(orgDefault, source, colorMode.preference)
    if (!mode) return
    colorMode.preference = mode
    localStorage.setItem(SOURCE_KEY, 'org')
  }

  return { colorMode, chooseMode, applyOrgDefault }
}
