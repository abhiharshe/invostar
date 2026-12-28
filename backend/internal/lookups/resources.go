package lookups

import "github.com/invostar/invostar/pkg/rbac"

// filterKind says how a query parameter is parsed before it reaches SQL.
type filterKind int

const (
	uuidFilter filterKind = iota // one id; anything else is a 400
	listFilter                   // comma separated text values, bound as text[]
	flagFilter                   // applied when the value is "true"; binds nothing
)

// filter is an optional narrowing a resource supports. The one "?" in cond becomes the placeholder.
type filter struct {
	kind filterKind
	cond string
}

// resource describes one dropdown source. Every field is SQL written here, never client input.
// The table being listed is always aliased t and must have id and organization_id.
type resource struct {
	name string
	// permissions unlock the resource (any one is enough). Empty means any signed-in user of the
	// organization, matching the list endpoint the same records already come from.
	permissions []string
	from        string
	label       string
	sublabel    string
	code        string // natural key; forms that store a code resolve their label through it
	data        string // jsonb: what a form copies from the chosen record. Money goes as text.
	search      []string
	selectable  string // hides records that must not be newly chosen; ids= still resolves them
	order       string
	filters     map[string]filter
}

var resources = []resource{
	{
		name:        "products",
		permissions: []string{rbac.CatalogProductView},
		from: `products t
			LEFT JOIN LATERAL (
				SELECT pv.id, pv.sku, pv.retail_price, pv.cost_price FROM product_variants pv
				WHERE pv.product_id = t.id AND pv.organization_id = t.organization_id
				ORDER BY pv.is_active DESC, pv.created_at, pv.sku LIMIT 1
			) v ON TRUE`,
		label:    `t.name`,
		sublabel: `COALESCE(v.sku, '')`,
		code:     `COALESCE(v.sku, '')`,
		data: `jsonb_build_object('product_type', t.product_type, 'variant_id', v.id,
			'retail_price', v.retail_price::text, 'cost_price', v.cost_price::text)`,
		search: []string{`t.name`,
			`(SELECT string_agg(pv.sku, ' ') FROM product_variants pv WHERE pv.product_id = t.id AND pv.organization_id = t.organization_id)`},
		selectable: `t.is_active`,
		order:      `t.name, t.id`,
		filters: map[string]filter{
			"exclude_type": {listFilter, `t.product_type <> ALL(?)`},
			"has_variants": {flagFilter, `(SELECT COUNT(*) FROM product_variants pv WHERE pv.product_id = t.id AND pv.organization_id = t.organization_id) > 1`},
		},
	},
	{
		name:        "variants",
		permissions: []string{rbac.CatalogProductView},
		from: `product_variants t
			JOIN products p ON p.id = t.product_id AND p.organization_id = t.organization_id
			JOIN uoms u ON u.id = p.base_uom_id AND u.organization_id = t.organization_id`,
		label:    `CASE WHEN t.variant_name IN ('', 'Default', 'Standard', p.name) THEN p.name ELSE p.name || ' - ' || t.variant_name END`,
		sublabel: `t.sku || ' • ' || u.code`,
		code:     `t.sku`,
		data: `jsonb_build_object('product_id', p.id, 'product_name', p.name, 'variant_name', t.variant_name,
			'sku', t.sku, 'uom_id', u.id, 'uom_code', u.code,
			'retail_price', t.retail_price::text, 'cost_price', t.cost_price::text,
			'units', COALESCE((
				SELECT jsonb_agg(jsonb_build_object('uom_id', c.uom_id, 'code', cu.code, 'factor', c.conversion_factor::text) ORDER BY c.conversion_factor)
				FROM product_uom_conversions c JOIN uoms cu ON cu.id = c.uom_id AND cu.organization_id = t.organization_id
				WHERE c.product_id = p.id AND c.organization_id = t.organization_id AND c.uom_id <> u.id), '[]'::jsonb))`,
		search: []string{`p.name`, `t.variant_name`, `t.sku`,
			`(SELECT string_agg(b.barcode, ' ') FROM barcodes b WHERE b.variant_id = t.id AND b.organization_id = t.organization_id)`},
		selectable: `t.is_active AND p.is_active`,
		order:      `p.name, t.created_at, t.id`,
	},
	{
		name:       "categories",
		from:       `categories t`,
		label:      `t.name`,
		sublabel:   `t.code`,
		code:       `t.code`,
		search:     []string{`t.name`, `t.code`},
		selectable: `t.is_active`,
		order:      `t.name, t.id`,
	},
	{
		name:       "brands",
		from:       `brands t`,
		label:      `t.name`,
		sublabel:   `t.code`,
		code:       `t.code`,
		search:     []string{`t.name`, `t.code`},
		selectable: `t.is_active`,
		order:      `t.name, t.id`,
	},
	{
		name:       "uoms",
		from:       `uoms t JOIN uom_categories c ON c.id = t.category_id AND c.organization_id = t.organization_id`,
		label:      `t.name || ' (' || t.code || ')'`,
		sublabel:   `c.name`,
		code:       `t.code`,
		search:     []string{`t.name`, `t.code`, `c.name`},
		selectable: `t.is_active`,
		order:      `c.name, t.name, t.id`,
		filters:    map[string]filter{"exclude_code": {listFilter, `t.code <> ALL(?)`}},
	},
	{
		name:        "customers",
		permissions: []string{rbac.CrmCustomerView},
		from:        `customers t`,
		label:       `t.name`,
		sublabel:    `COALESCE(NULLIF(t.phone, ''), NULLIF(t.email, ''), '')`,
		data: `jsonb_build_object('customer_type', t.customer_type, 'tax_id', t.tax_id,
			'payment_terms_days', t.payment_terms_days, 'store_credit_balance', t.store_credit_balance::text)`,
		search:     []string{`t.name`, `t.phone`, `t.email`, `t.tax_id`},
		selectable: `t.is_active`,
		order:      `t.name, t.id`,
	},
	{
		name:        "vendors",
		permissions: []string{rbac.ProcurementVendorView},
		from:        `vendors t`,
		label:       `t.name`,
		sublabel:    `COALESCE(NULLIF(t.contact_person, ''), NULLIF(t.phone, ''), NULLIF(t.email, ''), '')`,
		data:        `jsonb_build_object('payment_terms_days', t.payment_terms_days)`,
		search:      []string{`t.name`, `t.contact_person`, `t.phone`, `t.email`, `t.tax_id`},
		selectable:  `t.is_active`,
		order:       `t.name, t.id`,
	},
	{
		name:       "branches",
		from:       `branches t`,
		label:      `t.name`,
		sublabel:   `t.code`,
		code:       `t.code`,
		search:     []string{`t.name`, `t.code`},
		selectable: `t.is_active`,
		order:      `t.is_primary DESC, t.name, t.id`,
	},
	{
		name:       "warehouses",
		from:       `warehouses t LEFT JOIN branches b ON b.id = t.branch_id AND b.organization_id = t.organization_id`,
		label:      `t.name`,
		sublabel:   `t.code || ' • ' || COALESCE(b.name, 'Unassigned')`,
		code:       `t.code`,
		data:       `jsonb_build_object('branch_id', t.branch_id)`,
		search:     []string{`t.name`, `t.code`, `b.name`},
		selectable: `t.is_active`,
		order:      `t.is_primary DESC, t.name, t.id`,
		filters:    map[string]filter{"branch_id": {uuidFilter, `t.branch_id = ?`}},
	},
	{
		name:       "registers",
		from:       `registers t JOIN branches b ON b.id = t.branch_id AND b.organization_id = t.organization_id`,
		label:      `t.name || ' (' || t.code || ')'`,
		sublabel:   `b.name`,
		code:       `t.code`,
		search:     []string{`t.name`, `t.code`, `b.name`},
		selectable: `t.is_active`,
		order:      `b.name, t.name, t.id`,
	},
	{
		name:        "roles",
		permissions: []string{rbac.RbacRoleManage, rbac.RbacUserManage},
		from:        `roles t`,
		label:       `t.name`,
		sublabel:    `CASE WHEN t.is_system THEN 'System' ELSE 'Custom' END`,
		search:      []string{`t.name`},
		selectable:  `t.is_active`,
		order:       `t.is_system DESC, t.name, t.id`,
	},
	{
		name:        "assignees",
		permissions: []string{rbac.TicketsTicketView},
		from:        `users t`,
		label:       `t.full_name`,
		search:      []string{`t.full_name`},
		selectable:  `t.is_active`,
		order:       `t.full_name, t.id`,
	},
	{
		name:        "tax-categories",
		permissions: []string{rbac.TaxRateView},
		from:        `tax_categories t`,
		label:       `t.name`,
		sublabel:    `t.code`,
		code:        `t.code`,
		search:      []string{`t.name`, `t.code`},
		selectable:  `t.is_active`,
		order:       `t.name, t.id`,
	},
	{
		name:        "tax-groups",
		permissions: []string{rbac.TaxRateView},
		from:        `tax_groups t`,
		label:       `t.name`,
		sublabel:    `t.code`,
		code:        `t.code`,
		search:      []string{`t.name`, `t.code`},
		order:       `t.name, t.id`,
	},
	{
		name:        "accounts",
		permissions: []string{rbac.AccountingJournalView},
		from:        `accounts t`,
		label:       `t.account_number || ' - ' || t.name`,
		sublabel:    `t.account_type`,
		code:        `t.account_number`,
		search:      []string{`t.account_number`, `t.name`},
		selectable:  `t.is_active`,
		order:       `t.account_number, t.id`,
		filters:     map[string]filter{"type": {listFilter, `t.account_type = ANY(?)`}},
	},
	{
		name:        "fiscal-years",
		permissions: []string{rbac.AccountingReportFinancial},
		from:        `fiscal_years t`,
		label:       `t.name`,
		sublabel:    `to_char(t.start_date, 'YYYY-MM-DD') || ' to ' || to_char(t.end_date, 'YYYY-MM-DD') || ' • ' || INITCAP(t.status)`,
		code:        `t.code`,
		search:      []string{`t.name`, `t.code`},
		order:       `t.start_date DESC, t.id`,
	},
	{
		name:     "promotions",
		from:     `promotions t`,
		label:    `t.name`,
		sublabel: `INITCAP(REPLACE(t.promotion_type, '_', ' '))`,
		search:   []string{`t.name`, `t.promotion_type`},
		order:    `t.is_active DESC, t.created_at DESC, t.id`,
	},
	{
		name:        "invoices",
		permissions: []string{rbac.InvoicingInvoiceView},
		from:        `invoices t LEFT JOIN customers c ON c.id = t.customer_id AND c.organization_id = t.organization_id`,
		label:       `t.invoice_number`,
		sublabel:    `COALESCE(c.name, 'Customer') || ' • ' || t.currency_code || ' ' || to_char(t.total_amount, 'FM999999999999990.00')`,
		code:        `t.invoice_number`,
		data:        `jsonb_build_object('customer_id', t.customer_id)`,
		search:      []string{`t.invoice_number`, `c.name`},
		selectable:  `t.status <> 'cancelled'`,
		order:       `t.created_at DESC, t.id`,
		filters:     map[string]filter{"customer_id": {uuidFilter, `t.customer_id = ?`}},
	},
	{
		name:        "purchase-orders",
		permissions: []string{rbac.ProcurementPoView},
		from:        `purchase_orders t LEFT JOIN vendors v ON v.id = t.vendor_id AND v.organization_id = t.organization_id`,
		label:       `t.po_number`,
		sublabel:    `COALESCE(v.name, 'Vendor') || ' • ' || REPLACE(t.status, '_', ' ')`,
		code:        `t.po_number`,
		data:        `jsonb_build_object('vendor_id', t.vendor_id, 'status', t.status)`,
		search:      []string{`t.po_number`, `v.name`},
		order:       `t.created_at DESC, t.id`,
		filters:     map[string]filter{"vendor_id": {uuidFilter, `t.vendor_id = ?`}},
	},
}
