import { describe, expect, it } from 'vitest'
import { buildCombinations, combinationKey, suggestSku } from '~/utils/variants'

describe('variant combinations', () => {
  const combos = buildCombinations([
    { name: 'Colour', values: 'Red, Blue' },
    { name: 'Size', values: 'S, M, s, ' },
    { name: '', values: 'ignored' },
  ])

  it('builds every combination once, in the order entered', () => {
    expect(combos.map((c) => c.name)).toEqual(['Red / S', 'Red / M', 'Blue / S', 'Blue / M'])
    expect(combos[1].attributes).toEqual({ Colour: 'Red', Size: 'M' })
    expect(buildCombinations([{ name: 'Size', values: ' ' }])).toEqual([])
  })

  it('recognises an existing combination whatever the order or case', () => {
    expect(combinationKey({ Size: 'm', colour: 'RED' })).toBe(combinationKey(combos[1].attributes))
  })

  it('suggests a SKU', () => {
    expect(suggestSku('TEE', combos[1])).toBe('TEE-RED-M')
  })
})
