import { describe, it, expect } from 'vitest'
import { avgResolutionMinutes, slaCompliancePercent, formatDuration, type KpiTicket } from '../../utils/supportKpis'

const t = (created: string, due: string, resolved: string | null, status = 'open'): KpiTicket =>
  ({ status, created_at: created, sla_due_at: due, resolved_at: resolved })

describe('support KPIs', () => {
  it('averages resolution time over resolved tickets only', () => {
    const list = [
      t('2026-01-01T10:00:00Z', '2026-01-01T12:00:00Z', '2026-01-01T10:30:00Z', 'resolved'),
      t('2026-01-01T10:00:00Z', '2026-01-01T12:00:00Z', '2026-01-01T11:30:00Z', 'closed'),
      t('2026-01-01T10:00:00Z', '2026-01-01T12:00:00Z', null),
    ]
    expect(avgResolutionMinutes(list)).toBe(60)
    expect(avgResolutionMinutes([list[2]])).toBeNull()
    expect(avgResolutionMinutes([])).toBeNull()
  })

  it('computes SLA compliance with overdue open tickets as breaches', () => {
    const now = new Date('2026-01-01T13:00:00Z')
    const list = [
      t('2026-01-01T10:00:00Z', '2026-01-01T12:00:00Z', '2026-01-01T11:00:00Z'), // met
      t('2026-01-01T10:00:00Z', '2026-01-01T12:00:00Z', '2026-01-01T12:30:00Z'), // breached
      t('2026-01-01T10:00:00Z', '2026-01-01T12:30:00Z', null), // open, overdue: breach
      t('2026-01-01T10:00:00Z', '2026-01-01T18:00:00Z', null), // open, in window: not judged
    ]
    expect(slaCompliancePercent(list, now)).toBeCloseTo(33.33, 1)
    expect(slaCompliancePercent([list[3]], now)).toBeNull()
  })

  it('formats durations', () => {
    expect(formatDuration(null)).toBe('N/A')
    expect(formatDuration(42.4)).toBe('42 mins')
    expect(formatDuration(90)).toBe('1.5 hrs')
    expect(formatDuration(60 * 72)).toBe('3.0 days')
  })
})
