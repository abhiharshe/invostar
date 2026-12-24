package accounting

// Account numbers used by automated journal posting. Resolve them to account IDs
// with Service.GetAccountID; never hardcode a literal number elsewhere.
const (
	AcctCash                = "1010"
	AcctBank                = "1020"
	AcctReceivable          = "1200"
	AcctInventory           = "1300"
	AcctAccumDepreciation   = "1590"
	AcctPayable             = "2010"
	AcctSalesTaxPayable     = "2110"
	AcctOwnerCapital        = "3010"
	AcctRetainedEarnings    = "3020"
	AcctPOSRevenue          = "4010"
	AcctB2BRevenue          = "4020"
	AcctGainOnAssetDisposal = "4070"
	AcctFXGain              = "4080"
	AcctCOGS                = "5010"
	AcctRent                = "6010"
	AcctUtilities           = "6020"
	AcctInventoryShrinkage  = "6030"
	AcctFXLoss              = "6040"
	AcctDepreciationExpense = "6050"
	AcctLossOnAssetDisposal = "6060"
)

// StandardAccount is one row of the default chart of accounts.
type StandardAccount struct {
	Number string
	Name   string
	Type   AccountType
}

// StandardChart is the single source of truth for the default chart of accounts.
// Onboarding seeds from it, and seeds/02_essential_seed.sql must mirror it
// (enforced by TestSeedEssentialMatchesStandardChart).
var StandardChart = []StandardAccount{
	{AcctCash, "Cash on Hand (POS Register Drawer)", TypeAsset},
	{AcctBank, "Operating Checking Account (Bank)", TypeAsset},
	{AcctReceivable, "Accounts Receivable (Trade Debtors)", TypeAsset},
	{AcctInventory, "Merchandise Inventory Asset", TypeAsset},
	{AcctAccumDepreciation, "Accumulated Depreciation", TypeAsset},
	{AcctPayable, "Accounts Payable (Trade Creditors)", TypeLiability},
	{AcctSalesTaxPayable, "Sales Tax / VAT Payable (Output Tax)", TypeLiability},
	{AcctOwnerCapital, "Owner Capital", TypeEquity},
	{AcctRetainedEarnings, "Retained Earnings", TypeEquity},
	{AcctPOSRevenue, "Retail POS Sales Revenue", TypeRevenue},
	{AcctB2BRevenue, "B2B Commercial Sales Revenue", TypeRevenue},
	{AcctGainOnAssetDisposal, "Gain on Asset Disposal", TypeRevenue},
	{AcctFXGain, "Realized Foreign Exchange Gain", TypeRevenue},
	{AcctCOGS, "Cost of Goods Sold (COGS)", TypeExpense},
	{AcctRent, "Store Rent Expense", TypeExpense},
	{AcctUtilities, "Utilities & Power Expense", TypeExpense},
	{AcctInventoryShrinkage, "Inventory Shrinkage & Damage", TypeExpense},
	{AcctFXLoss, "Realized Foreign Exchange Loss", TypeExpense},
	{AcctDepreciationExpense, "Depreciation Expense", TypeExpense},
	{AcctLossOnAssetDisposal, "Loss on Asset Disposal", TypeExpense},
}
