import { describe, expect, it } from 'vitest'
import { ERROR, initialState, press } from '~/utils/calculator'

const run = (keys: string) => [...keys].reduce(press, initialState()).display

describe('POS calculator', () => {
  it.each([
    ['12+30=', '42'],
    ['2+3*4=', '20'],
    ['0.1+0.2=', '0.3'],
    ['100-101=', '-1'],
    ['200+10%=', '220'],
    ['200-10%=', '180'],
    ['200*10%=', '20'],
    ['5+-3=', '2'],
    ['9/2=', '4.5'],
    ['1..5+1=', '2.5'],
    ['007', '7'],
    ['12+3=4', '4'],
  ])('%s gives %s', (keys, result) => {
    expect(run(keys)).toBe(result)
  })

  it('reports division by zero and recovers on the next digit', () => {
    expect(run('5/0=')).toBe(ERROR)
    expect(run('5/0=+')).toBe(ERROR)
    expect(run('5/0=7')).toBe('7')
  })

  it('deletes the last digit and clears', () => {
    expect(['1', '2', 'Backspace'].reduce(press, initialState()).display).toBe('1')
    expect(['1', 'Backspace'].reduce(press, initialState()).display).toBe('0')
    expect(run('12+3C')).toBe('0')
  })
})
