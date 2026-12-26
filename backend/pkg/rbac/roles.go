package rbac

// System role names created for every organization (seed 02, onboarding, migration 000011).
const (
	RoleOwner               = "Organization Owner"
	RoleStoreManager        = "Store Manager"
	RoleCashier             = "Cashier"
	RoleWarehouseSupervisor = "Warehouse Supervisor"
	RoleStaffAccountant     = "Staff Accountant"
)

// SystemRole is a built-in role: its name, description and granted permission keys.
// Owner has AllPermissions=true and an empty Grants list (it receives the full registry).
type SystemRole struct {
	Name, Description string
	AllPermissions    bool
	Grants            []string
}

// SystemRoles is the grant table documented in docs/08_RBAC_SYSTEM.md section 7. seed 02 and
// migration 000011 carry the same table in SQL; TestSeedEssentialRoleGrantsMatch and the
// migration test keep them in step.
var SystemRoles = []SystemRole{
	{Name: RoleOwner, Description: "Full unrestricted access across all organization branches", AllPermissions: true},
	{Name: RoleStoreManager, Description: "POS counter supervisor, inventory transfers, and sales reports", Grants: []string{
		PosCartView,
		PosCartDiscount,
		PosCartPriceOverride,
		PosCartVoid,
		PosCartPark,
		PosSessionOpen,
		PosSessionClose,
		PosSessionSafeDrop,
		PosReturnProcess,
		PosOrderView,
		PosOrderCreate,
		CatalogProductView,
		CatalogProductCreate,
		CatalogProductEdit,
		CatalogPriceViewCost,
		CatalogPriceEdit,
		PromotionsPromotionManage,
		InventoryStockView,
		InventoryTransferCreate,
		InventoryTransferApprove,
		InventoryTransferReceive,
		InventoryAdjustCreate,
		InventoryLedgerView,
		InventoryStocktakeManage,
		InventoryReorderManage,
		InvoicingQuoteView,
		InvoicingQuoteCreate,
		InvoicingQuoteUpdate,
		InvoicingInvoiceView,
		InvoicingInvoiceCreate,
		InvoicingInvoiceApprove,
		InvoicingInvoiceCancel,
		InvoicingCreditNoteCreate,
		InvoicingPaymentRecord,
		InvoicingProformaManage,
		InvoicingDeliveryChallanManage,
		CrmCustomerView,
		CrmCustomerManage,
		ProcurementVendorView,
		ProcurementPoView,
		ProcurementPoCreate,
		ProcurementGrnView,
		ProcurementBillView,
		TaxRateView,
		ReportsAnalyticsView,
		AuditLogView,
		TicketsTicketView,
		TicketsTicketManage,
	}},
	{Name: RoleCashier, Description: "Point-of-sale checkout counter and receipt printing", Grants: []string{
		PosCartView,
		PosCartDiscount,
		PosCartPriceOverride,
		PosCartVoid,
		PosCartPark,
		PosSessionOpen,
		PosSessionClose,
		PosSessionSafeDrop,
		PosReturnProcess,
		PosOrderView,
		PosOrderCreate,
		CatalogProductView,
		InventoryStockView,
		TaxRateView,
		CrmCustomerView,
	}},
	{Name: RoleWarehouseSupervisor, Description: "Warehouse stock intake, adjustments, and dispatch", Grants: []string{
		InventoryStockView,
		InventoryTransferCreate,
		InventoryTransferApprove,
		InventoryTransferReceive,
		InventoryAdjustCreate,
		InventoryLedgerView,
		InventoryStocktakeManage,
		InventoryReorderManage,
		CatalogProductView,
		CatalogProductCreate,
		CatalogProductEdit,
		ProcurementVendorView,
		ProcurementPoView,
		ProcurementPoCreate,
		ProcurementGrnView,
		ProcurementGrnCreate,
		TicketsTicketView,
	}},
	{Name: RoleStaffAccountant, Description: "General ledger, journal postings, and tax reports", Grants: []string{
		AccountingJournalView,
		AccountingJournalPost,
		AccountingPeriodLock,
		AccountingReportFinancial,
		AccountingAccountManage,
		AccountingAssetView,
		AccountingAssetManage,
		AccountingFiscalYearManage,
		InvoicingQuoteView,
		InvoicingInvoiceView,
		InvoicingCreditNoteCreate,
		InvoicingPaymentRecord,
		ProcurementVendorView,
		ProcurementPoView,
		ProcurementGrnView,
		ProcurementBillView,
		ProcurementBillRecord,
		ProcurementDebitNoteCreate,
		TaxRateView,
		TaxRateManage,
		ReportsAnalyticsView,
		AuditLogView,
		CatalogProductView,
		CatalogPriceViewCost,
		InventoryStockView,
		InventoryLedgerView,
		CrmCustomerView,
	}},
}
