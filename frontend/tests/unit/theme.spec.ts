import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { COLOR_SCHEMES, MIN_CONTRAST, contrastWithWhite, modeToApply, themeAttrs, themeValue } from '~/utils/theme'

const css = readFileSync(path.resolve(import.meta.dirname, '../../assets/css/main.css'), 'utf8')

describe('colour schemes', () => {
  it.each(COLOR_SCHEMES.map((s) => s.id))('%s is defined and readable under white text', (id) => {
    const hex = css.match(new RegExp(`\\[data-theme='${id}'\\]\\s*\\{ --color-primary: (#[0-9a-f]{6})`))?.[1]
    expect(hex, `no CSS block for ${id}`).toBeDefined()
    expect(contrastWithWhite(hex!)).toBeGreaterThanOrEqual(MIN_CONTRAST)
  })

  it('offers exactly the presets the backend accepts', () => {
    const go = readFileSync(path.resolve(import.meta.dirname, '../../../backend/internal/settings/branding.go'), 'utf8')
    const block = go.match(/colorSchemes = map\[string\]bool\{([^}]*)\}/)![1]
    const accepted = [...block.matchAll(/"([a-z]+)": true/g)].map((m) => m[1])
    expect(accepted.sort()).toEqual([...COLOR_SCHEMES.map((s) => s.id), 'custom'].sort())
  })

  it('renders presets, custom colours and junk cookie values', () => {
    expect(themeAttrs('teal')).toEqual({ 'data-theme': 'teal' })
    expect(themeAttrs(themeValue('custom', '#1d4ed8'))).toEqual({ 'data-theme': 'custom', style: '--color-primary: #1d4ed8' })
    for (const junk of [null, '', 'neon', '#fff', '#1d4ed8;color:red']) {
      expect(themeAttrs(junk)).toEqual({ 'data-theme': 'plum' })
    }
  })
})

describe('organization default mode', () => {
  it('applies to a browser with no choice of its own', () => {
    expect(modeToApply('dark', null, 'system')).toBe('dark')
    expect(modeToApply('light', 'org', 'dark')).toBe('light')
    expect(modeToApply('system', 'org', 'dark')).toBe('system')
  })

  it('never overrides a choice made by hand', () => {
    expect(modeToApply('dark', 'user', 'light')).toBeNull()
    expect(modeToApply('dark', null, 'light')).toBeNull()
    expect(modeToApply('', 'org', 'light')).toBeNull()
  })
})
