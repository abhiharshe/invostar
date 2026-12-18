export interface Assignee {
  id: string
  full_name: string
}

export interface Ticket {
  id: string
  ticket_number: string
  title: string
  description: string
  category: string
  source: string
  priority: string
  status: string
  reporter_name: string
  assigned_to?: string
  assigned_user_id?: string | null
  sla_due_at: string
  resolved_at?: string | null
  created_at: string
  comments_count?: number
}

export interface TicketComment {
  id: string
  ticket_id: string
  author_name: string
  comment_text: string
  is_internal_note: boolean
  created_at: string
}

export const TICKET_CATEGORIES = [
  { value: 'pos_hardware', label: 'POS Hardware' },
  { value: 'inventory', label: 'Inventory & Transfer' },
  { value: 'billing', label: 'Billing & Invoice' },
  { value: 'customer', label: 'Customer Inquiry' },
]

export const TICKET_STATUSES = [
  { value: 'new', label: 'New' },
  { value: 'assigned', label: 'Assigned' },
  { value: 'in_progress', label: 'In Progress' },
  { value: 'pending_customer', label: 'Pending Customer' },
  { value: 'pending_internal', label: 'Pending Internal' },
  { value: 'resolved', label: 'Resolved' },
  { value: 'closed', label: 'Closed' },
]

export const statusLabel = (s: string) => TICKET_STATUSES.find((x) => x.value === s)?.label ?? s.replace(/_/g, ' ')
