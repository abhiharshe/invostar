import { describe, expect, it } from 'vitest'
import { formatDateIn, formatDateTimeIn } from '../../utils/datetime'

const style = { timezone: 'Asia/Kolkata', date_format: 'DD/MM/YYYY', time_format: '24h' }

describe('organization date formatting', () => {
  it('converts an instant into the organization time zone', () => {
    expect(formatDateTimeIn('2026-12-31T20:00:00Z', style)).toBe('01/01/2027 01:30')
  })

  it('keeps calendar days fixed in zones west of UTC', () => {
    const newYork = { ...style, timezone: 'America/New_York' }
    expect(formatDateIn('2026-03-05', newYork)).toBe('05/03/2026')
    expect(formatDateIn('2026-03-05T00:00:00Z', newYork)).toBe('05/03/2026')
  })

  it('applies each date format', () => {
    const on = (date_format: string) => formatDateIn('2026-03-05', { ...style, date_format })
    expect(on('MM/DD/YYYY')).toBe('03/05/2026')
    expect(on('YYYY-MM-DD')).toBe('2026-03-05')
    expect(on('DD MMM YYYY')).toBe('05 Mar 2026')
  })

  it('shows a dash for a missing date', () => {
    expect(formatDateIn(undefined, style)).toBe('-')
  })
})
