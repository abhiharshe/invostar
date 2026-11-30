package rbac

// Permission keys use the format <domain>:<resource>:<action>. They are untyped string
// constants so they pass straight to RequirePermission. Registry (below) lists the same keys
// with display metadata; permissions_test.go keeps both in step with
// backend/seeds/01_system_seed.sql. To add a permission, see docs/08_RBAC_SYSTEM.md section 8.

// POS Billing Counter
const (
	PosCartView          = "pos:cart:view"
	PosCartDiscount      = "pos:cart:discount"
	PosCartPriceOverride = "pos:cart:price_override"
	PosCartVoid          = "pos:cart:void"
	PosCartPark          = "pos:cart:park"
	PosSessionOpen       = "pos:session:open"
	PosSessionClose      = "pos:session:close"
	PosSessionSafeDrop   = "pos:session:safe_drop"
	PosReturnProcess     = "pos:return:process"
	PosOrderView         = "pos:order:view"
	PosOrderCreate       = "pos:order:create"
)

// Catalog & Product Master
const (
	CatalogProductView   = "catalog:product:view"
	CatalogProductCreate = "catalog:product:create"
	CatalogProductEdit   = "catalog:product:edit"
	CatalogProductDelete = "catalog:product:delete"
	CatalogPriceViewCost = "catalog:price:view_cost"
	CatalogPriceEdit     = "catalog:price:edit"
)

// Promotions
const (
	PromotionsPromotionManage = "promotions:promotion:manage"
)

// Inventory Control
const (
	InventoryStockView       = "inventory:stock:view"
	InventoryTransferCreate  = "inventory:transfer:create"
	InventoryTransferApprove = "inventory:transfer:approve"
	InventoryTransferReceive = "inventory:transfer:receive"
	InventoryAdjustCreate    = "inventory:adjust:create"
	InventoryLedgerView      = "inventory:ledger:view"
	InventoryStocktakeManage = "inventory:stocktake:manage"
	InventoryReorderManage   = "inventory:reorder:manage"
)

// B2B Sales & Invoicing
const (
	InvoicingQuoteView             = "invoicing:quote:view"
	InvoicingQuoteCreate           = "invoicing:quote:create"
	InvoicingQuoteUpdate           = "invoicing:quote:update"
	InvoicingInvoiceView           = "invoicing:invoice:view"
	InvoicingInvoiceCreate         = "invoicing:invoice:create"
	InvoicingInvoiceApprove        = "invoicing:invoice:approve"
	InvoicingInvoiceCancel         = "invoicing:invoice:cancel"
	InvoicingCreditNoteCreate      = "invoicing:credit_note:create"
	InvoicingPaymentRecord         = "invoicing:payment:record"
	InvoicingProformaManage        = "invoicing:proforma:manage"
	InvoicingDeliveryChallanManage = "invoicing:delivery_challan:manage"
)

// CRM
const (
	CrmCustomerView   = "crm:customer:view"
	CrmCustomerManage = "crm:customer:manage"
)

// Procurement & Vendors
const (
	ProcurementVendorView      = "procurement:vendor:view"
	ProcurementVendorManage    = "procurement:vendor:manage"
	ProcurementPoView          = "procurement:po:view"
	ProcurementPoCreate        = "procurement:po:create"
	ProcurementPoApprove       = "procurement:po:approve"
	ProcurementGrnView         = "procurement:grn:view"
	ProcurementGrnCreate       = "procurement:grn:create"
	ProcurementBillView        = "procurement:bill:view"
	ProcurementBillRecord      = "procurement:bill:record"
	ProcurementDebitNoteCreate = "procurement:debit_note:create"
)

// Tax
const (
	TaxRateView   = "tax:rate:view"
	TaxRateManage = "tax:rate:manage"
)

// Double-Entry Accounting
const (
	AccountingJournalView      = "accounting:journal:view"
	AccountingJournalPost      = "accounting:journal:post"
	AccountingPeriodLock       = "accounting:period:lock"
	AccountingReportFinancial  = "accounting:report:financial"
	AccountingAccountManage    = "accounting:account:manage"
	AccountingAssetView        = "accounting:asset:view"
	AccountingAssetManage      = "accounting:asset:manage"
	AccountingFiscalYearManage = "accounting:fiscal_year:manage"
)

// Collaboration & Support Desk
const (
	ChatChannelCreate   = "chat:channel:create"
	ChatBroadcastSend   = "chat:broadcast:send"
	ChatMessageView     = "chat:message:view"
	ChatMessageSend     = "chat:message:send"
	TicketsTicketView   = "tickets:ticket:view"
	TicketsTicketManage = "tickets:ticket:manage"
)

// WhatsApp Cloud API
const (
	WhatsappMessageSend    = "whatsapp:message:send"
	WhatsappTemplateManage = "whatsapp:template:manage"
)

// RBAC, Settings & Audit
const (
	RbacRoleManage          = "rbac:role:manage"
	RbacUserManage          = "rbac:user:manage"
	SettingsGeneralManage   = "settings:general:manage"
	SettingsUomManage       = "settings:uom:manage"
	SettingsBranchManage    = "settings:branch:manage"
	SettingsWarehouseManage = "settings:warehouse:manage"
	SettingsRegisterManage  = "settings:register:manage"
	AuditLogView            = "audit:log:view"
)

// Reports
const (
	ReportsAnalyticsView = "reports:analytics:view"
)

// PermissionDef describes one registry entry (mirrors a row of the permissions table).
type PermissionDef struct {
	Code, Domain, Resource, Action, Name, Description string
}

// Registry lists every permission key, grouped by domain, in seed order.
var Registry = []PermissionDef{
	// POS Billing Counter
	{PosCartView, "pos", "cart", "view", "View POS Billing Counter", "Access the high-speed cashier checkout terminal"},
	{PosCartDiscount, "pos", "cart", "discount", "Apply Cart Discounts", "Apply percentage or flat amount discounts to cart or items"},
	{PosCartPriceOverride, "pos", "cart", "price_override", "Override Selling Price", "Authorize manual price changes during cashier checkout"},
	{PosCartVoid, "pos", "cart", "void", "Void Items / Cancel Cart", "Cancel active cashier carts or void specific line items"},
	{PosCartPark, "pos", "cart", "park", "Park and Recall Orders", "Temporarily suspend and restore cashier cart sessions"},
	{PosSessionOpen, "pos", "session", "open", "Open Cashier Session", "Start register shift and submit opening cash float"},
	{PosSessionClose, "pos", "session", "close", "Close Cashier Session", "Close register shift and generate Z-Report cash count"},
	{PosSessionSafeDrop, "pos", "session", "safe_drop", "Execute Cash Safe Drop", "Record mid-shift cash drop to store vault"},
	{PosReturnProcess, "pos", "return", "process", "Process Sales Returns", "Refund customer purchases or process exchange items"},
	{PosOrderView, "pos", "order", "view", "View POS Orders", "Open completed POS orders and receipts"},
	{PosOrderCreate, "pos", "order", "create", "Complete POS Checkout", "Submit POS orders and sync offline order batches"},
	// Catalog & Product Master
	{CatalogProductView, "catalog", "product", "view", "View Product Catalog", "Browse products, variants, SKUs, and retail pricing"},
	{CatalogProductCreate, "catalog", "product", "create", "Create Products", "Add new products, variants, barcodes, and UOM conversions"},
	{CatalogProductEdit, "catalog", "product", "edit", "Edit Products", "Modify product details, categories, and barcodes"},
	{CatalogProductDelete, "catalog", "product", "delete", "Archive / Delete Products", "Remove or disable products from catalog"},
	{CatalogPriceViewCost, "catalog", "price", "view_cost", "View Cost Prices", "Access confidential vendor purchase costs and gross margins"},
	{CatalogPriceEdit, "catalog", "price", "edit", "Edit Price Tiers", "Update retail, wholesale, and minimum selling price tiers"},
	// Promotions
	{PromotionsPromotionManage, "promotions", "promotion", "manage", "Manage Promotions and Coupons", "Create, edit and delete promotions, discount rules and coupons"},
	// Inventory Control
	{InventoryStockView, "inventory", "stock", "view", "View Stock Balances", "Inspect warehouse stock levels on hand and reserved"},
	{InventoryTransferCreate, "inventory", "transfer", "create", "Create Stock Transfers", "Initiate inter-warehouse inventory transit requests"},
	{InventoryTransferApprove, "inventory", "transfer", "approve", "Approve Stock Transfers", "Authorize and dispatch in-transit warehouse shipments"},
	{InventoryTransferReceive, "inventory", "transfer", "receive", "Receive Stock Transfers", "Confirm receipt and record destination inventory counts"},
	{InventoryAdjustCreate, "inventory", "adjust", "create", "Create Stock Adjustments", "Record shrinkage, damage, spoilage, or audit variances"},
	{InventoryLedgerView, "inventory", "ledger", "view", "View Stock Ledger", "Inspect the stock movement ledger and valuation history"},
	{InventoryStocktakeManage, "inventory", "stocktake", "manage", "Manage Stocktakes", "Run cycle counts and physical stocktakes and post count variances"},
	{InventoryReorderManage, "inventory", "reorder", "manage", "Manage Reorder Rules", "Configure reorder points, minimum levels and replenishment rules"},
	// B2B Sales & Invoicing
	{InvoicingQuoteView, "invoicing", "quote", "view", "View Quotations", "Browse B2B quotations and estimates"},
	{InvoicingQuoteCreate, "invoicing", "quote", "create", "Create B2B Quotations", "Author estimates and quotations for commercial clients"},
	{InvoicingQuoteUpdate, "invoicing", "quote", "update", "Edit Quotations", "Edit quotations and change their status"},
	{InvoicingInvoiceView, "invoicing", "invoice", "view", "View Invoices", "Browse sales invoices, credit notes and invoice PDF data"},
	{InvoicingInvoiceCreate, "invoicing", "invoice", "create", "Create Invoices", "Draft commercial sales invoices and proformas"},
	{InvoicingInvoiceApprove, "invoicing", "invoice", "approve", "Finalize Invoices", "Issue formal tax invoices and post to receivables"},
	{InvoicingInvoiceCancel, "invoicing", "invoice", "cancel", "Cancel Invoices", "Cancel or void issued sales invoices"},
	{InvoicingCreditNoteCreate, "invoicing", "credit_note", "create", "Issue Credit Notes", "Approve customer credit notes and price adjustments"},
	{InvoicingPaymentRecord, "invoicing", "payment", "record", "Record Payments", "Log full or partial invoice customer settlements"},
	{InvoicingProformaManage, "invoicing", "proforma", "manage", "Manage Proforma Invoices", "Create and finalize proforma invoices and record advance payments"},
	{InvoicingDeliveryChallanManage, "invoicing", "delivery_challan", "manage", "Manage Delivery Challans", "Create and manage delivery challans against invoices"},
	// CRM
	{CrmCustomerView, "crm", "customer", "view", "View Customers", "Browse customer accounts and CRM metrics"},
	{CrmCustomerManage, "crm", "customer", "manage", "Manage Customers", "Create, edit and delete customer accounts"},
	// Procurement & Vendors
	{ProcurementVendorView, "procurement", "vendor", "view", "View Vendors", "Browse the vendor directory"},
	{ProcurementVendorManage, "procurement", "vendor", "manage", "Manage Vendors", "Create, edit and deactivate vendors"},
	{ProcurementPoView, "procurement", "po", "view", "View Purchase Orders", "Browse vendor purchase orders"},
	{ProcurementPoCreate, "procurement", "po", "create", "Create Purchase Orders", "Generate vendor purchase orders"},
	{ProcurementPoApprove, "procurement", "po", "approve", "Approve Purchase Orders", "Authorize purchase orders for vendor dispatch"},
	{ProcurementGrnView, "procurement", "grn", "view", "View GRNs", "Browse goods received notes"},
	{ProcurementGrnCreate, "procurement", "grn", "create", "Process GRN Intake", "Verify warehouse intake and allocate landed costs"},
	{ProcurementBillView, "procurement", "bill", "view", "View Vendor Bills", "Browse vendor bills, payments and debit notes"},
	{ProcurementBillRecord, "procurement", "bill", "record", "Process Vendor Bills", "Log accounts payable vendor bills and debit notes"},
	{ProcurementDebitNoteCreate, "procurement", "debit_note", "create", "Issue Debit Notes", "Issue vendor debit notes against bills"},
	// Tax
	{TaxRateView, "tax", "rate", "view", "View Tax Setup", "Browse tax categories, rates and groups"},
	{TaxRateManage, "tax", "rate", "manage", "Manage Tax Setup", "Create and edit tax categories, rates and groups"},
	// Double-Entry Accounting
	{AccountingJournalView, "accounting", "journal", "view", "View General Ledger", "Inspect automated and manual double-entry journal entries"},
	{AccountingJournalPost, "accounting", "journal", "post", "Post Manual Journals", "Create manual adjusting or reversing journal entries"},
	{AccountingPeriodLock, "accounting", "period", "lock", "Lock Fiscal Periods", "Perform soft and hard period lock closes"},
	{AccountingReportFinancial, "accounting", "report", "financial", "View Financial Statements", "Generate P&L, Balance Sheet, and Trial Balance"},
	{AccountingAccountManage, "accounting", "account", "manage", "Manage Chart of Accounts", "Create and edit ledger accounts"},
	{AccountingAssetView, "accounting", "asset", "view", "View Fixed Assets", "Browse the fixed asset register and depreciation"},
	{AccountingAssetManage, "accounting", "asset", "manage", "Manage Fixed Assets", "Post depreciation and dispose fixed assets"},
	{AccountingFiscalYearManage, "accounting", "fiscal_year", "manage", "Manage Fiscal Years", "Create and close fiscal years"},
	// Collaboration & Support Desk
	{ChatChannelCreate, "chat", "channel", "create", "Create Chat Channels", "Open department, branch, or transaction chat rooms"},
	{ChatBroadcastSend, "chat", "broadcast", "send", "Send Announcements", "Broadcast high-priority alerts to store staff"},
	{ChatMessageView, "chat", "message", "view", "View Chat Messages", "Read team chat channels and messages"},
	{ChatMessageSend, "chat", "message", "send", "Send Chat Messages", "Post messages to team chat channels"},
	{TicketsTicketView, "tickets", "ticket", "view", "View Support Tickets", "Access internal and customer support escalations"},
	{TicketsTicketManage, "tickets", "ticket", "manage", "Manage Support Tickets", "Assign, update priority, and resolve support tickets"},
	// WhatsApp Cloud API
	{WhatsappMessageSend, "whatsapp", "message", "send", "Send WhatsApp Messages", "Dispatch receipts, e-invoices, and chat messages"},
	{WhatsappTemplateManage, "whatsapp", "template", "manage", "Manage HSM Templates", "Configure and verify WhatsApp notification templates"},
	// RBAC, Settings & Audit
	{RbacRoleManage, "rbac", "role", "manage", "Manage Roles & Permissions", "Create dynamic roles and configure permission matrices"},
	{RbacUserManage, "rbac", "user", "manage", "Manage User Accounts", "Invite, activate, lock, or reset user credentials"},
	{SettingsGeneralManage, "settings", "general", "manage", "Manage System Settings", "Configure tenant-wide, branch, and register settings"},
	{SettingsUomManage, "settings", "uom", "manage", "Manage Units of Measure", "Create units of measure and conversion ratios"},
	{SettingsBranchManage, "settings", "branch", "manage", "Manage Branches", "Create, edit and deactivate branches"},
	{SettingsWarehouseManage, "settings", "warehouse", "manage", "Manage Warehouses", "Create, edit and deactivate warehouses"},
	{SettingsRegisterManage, "settings", "register", "manage", "Manage POS Registers", "Create, edit and deactivate POS registers and printer profiles"},
	{AuditLogView, "audit", "log", "view", "View Audit Logs", "Inspect the security and configuration audit trail and POS override reports"},
	// Reports
	{ReportsAnalyticsView, "reports", "analytics", "view", "View Business Analytics", "Access executive dashboards, sales KPIs, and audit trails"},
}
