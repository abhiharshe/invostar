// Which quotations are still live. The server enforces the same date rule on conversion.

interface Dated {
  status: string
  valid_until: string
}

function localDate(now: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}

/** A draft or sent quotation past its date. An accepted one was agreed in time. */
export function isLapsed(q: Dated, now = new Date()): boolean {
  return (q.status === 'draft' || q.status === 'sent') && q.valid_until.slice(0, 10) < localDate(now)
}

/** Still open: not rejected, expired, converted or past its date. */
export function isActive(q: Dated, now = new Date()): boolean {
  return ['draft', 'sent', 'accepted'].includes(q.status) && !isLapsed(q, now)
}
