export interface KpiTicket {
  status: string
  created_at: string
  sla_due_at: string
  resolved_at?: string | null
}

const isDone = (t: KpiTicket) => !!t.resolved_at

/** Mean minutes from creation to resolution over resolved tickets; null when none resolved yet. */
export function avgResolutionMinutes(tickets: KpiTicket[]): number | null {
  const mins = tickets
    .filter(isDone)
    .map((t) => (new Date(t.resolved_at as string).getTime() - new Date(t.created_at).getTime()) / 60000)
    .filter((m) => Number.isFinite(m) && m >= 0)
  if (!mins.length) return null
  return mins.reduce((a, b) => a + b, 0) / mins.length
}

/**
 * Share (0-100) of tickets that met their SLA. A resolved ticket meets it when resolved_at is on
 * or before sla_due_at; an unresolved ticket already past its due time counts as a breach.
 * Unresolved tickets still inside their window are not yet judged. Null when nothing is judged.
 */
export function slaCompliancePercent(tickets: KpiTicket[], now: Date = new Date()): number | null {
  let judged = 0
  let met = 0
  for (const t of tickets) {
    const due = new Date(t.sla_due_at).getTime()
    if (isDone(t)) {
      judged++
      if (new Date(t.resolved_at as string).getTime() <= due) met++
    } else if (now.getTime() > due) {
      judged++
    }
  }
  if (!judged) return null
  return (met / judged) * 100
}

export function formatDuration(minutes: number | null): string {
  if (minutes === null) return 'N/A'
  if (minutes < 60) return `${Math.round(minutes)} mins`
  const h = minutes / 60
  if (h < 48) return `${h.toFixed(1)} hrs`
  return `${(h / 24).toFixed(1)} days`
}
