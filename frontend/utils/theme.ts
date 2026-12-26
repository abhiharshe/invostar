// Organization-wide colour scheme and default light/dark mode. Scheme colours live in
// assets/css/main.css; the backend allowlist is in internal/settings/branding.go.

export const COLOR_SCHEMES = [
  { id: 'plum', label: 'Plum (default)' },
  { id: 'blue', label: 'Blue' },
  { id: 'teal', label: 'Teal' },
  { id: 'indigo', label: 'Indigo' },
  { id: 'slate', label: 'Slate' },
  { id: 'navy', label: 'Navy' },
  { id: 'violet', label: 'Violet' },
  { id: 'berry', label: 'Berry' },
  { id: 'cyan', label: 'Cyan' },
  { id: 'bronze', label: 'Bronze' },
  { id: 'graphite', label: 'Graphite' },
  { id: 'orange', label: 'Orange' },
] as const

export const DEFAULT_SCHEME = 'plum'
export const COLOR_MODES = ['light', 'dark', 'system'] as const
export type ColorMode = (typeof COLOR_MODES)[number]
export type ModeSource = 'user' | 'org' | null

const HEX = /^#[0-9a-f]{6}$/i
/** Lowest contrast for white text on primary buttons (below WCAG AA's 4.5). Same limit in branding.go. */
export const MIN_CONTRAST = 4.0

export function contrastWithWhite(hex: string): number {
  if (!HEX.test(hex)) return 0
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 1.05 / (0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05)
}

/** The value kept in the cookie: a preset id, or the hex of a custom colour. */
export function themeValue(scheme: string, primaryColor: string): string {
  return scheme === 'custom' ? primaryColor : scheme
}

/** <html> attributes for a stored value. The value may come from a cookie, so never trust it. */
export function themeAttrs(value: string | null | undefined): { 'data-theme': string; style?: string } {
  if (value && HEX.test(value)) return { 'data-theme': 'custom', style: `--color-primary: ${value}` }
  const known = COLOR_SCHEMES.some((s) => s.id === value)
  return { 'data-theme': known ? (value as string) : DEFAULT_SCHEME }
}

/**
 * The mode to switch to for the organization default, or null to leave the browser as it is.
 * A mode the person picked wins. 'source' is null before anything was recorded; a stored
 * light or dark from that time was also picked by hand.
 */
export function modeToApply(orgDefault: string, source: ModeSource, current: string): ColorMode | null {
  if (!COLOR_MODES.includes(orgDefault as ColorMode)) return null
  if (source === 'user' || (source === null && current !== 'system')) return null
  return orgDefault as ColorMode
}
