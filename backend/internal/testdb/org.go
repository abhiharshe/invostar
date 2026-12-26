package testdb

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// querier is satisfied by *pgxpool.Pool and pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Org is a throwaway organization with the standard chart of accounts, one branch, one
// warehouse, one register and one cashier user.
type Org struct {
	ID          uuid.UUID
	BranchID    uuid.UUID
	WarehouseID uuid.UUID
	RegisterID  uuid.UUID
	UserID      uuid.UUID
	Code        string

	q querier
}

// WithIdentity returns ctx carrying an authctx.Identity for the org's cashier user.
func WithIdentity(ctx context.Context, org Org) context.Context {
	return authctx.WithIdentity(ctx, org.Identity())
}

// Identity is the org's cashier identity (no permissions set).
func (o Org) Identity() authctx.Identity {
	return authctx.Identity{OrganizationID: o.ID, UserID: o.UserID}
}

// NewOrg creates a throwaway organization that is committed (handlers open their own
// transactions) and deleted, together with everything it owns, on cleanup. The cleanup fails the
// test if any row referencing the organization remains.
func NewOrg(t testing.TB, pool *pgxpool.Pool) Org {
	t.Helper()
	org, err := insertOrg(pool)
	// Register the delete before checking err: a partially created org must still be removed.
	if org.ID != uuid.Nil {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := cleanupOrg(ctx, pool, org.ID); err != nil {
				t.Errorf("testdb cleanup of org %s: %v", org.ID, err)
			}
		})
	}
	if err != nil {
		t.Fatalf("testdb: creating org: %v", err)
	}
	return org
}

func createOrg(t testing.TB, q querier) Org {
	t.Helper()
	org, err := insertOrg(q)
	if err != nil {
		t.Fatalf("testdb: creating org: %v", err)
	}
	return org
}

func insertOrg(q querier) (Org, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	o := Org{q: q, Code: "TST-" + uuid.NewString()}
	if err := q.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Test Org', $1) RETURNING id`, o.Code).Scan(&o.ID); err != nil {
		return Org{}, fmt.Errorf("organization: %w", err)
	}
	for _, a := range accounting.StandardChart {
		if _, err := q.Exec(ctx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`,
			o.ID, a.Number, a.Name, string(a.Type)); err != nil {
			return o, fmt.Errorf("account %s: %w", a.Number, err)
		}
	}
	if err := q.QueryRow(ctx, `INSERT INTO branches (organization_id, name, code, is_primary) VALUES ($1,'Main','BR1',TRUE) RETURNING id`, o.ID).Scan(&o.BranchID); err != nil {
		return o, fmt.Errorf("branch: %w", err)
	}
	if err := q.QueryRow(ctx, `INSERT INTO warehouses (organization_id, name, code, is_primary) VALUES ($1,'Warehouse','WH1',TRUE) RETURNING id`, o.ID).Scan(&o.WarehouseID); err != nil {
		return o, fmt.Errorf("warehouse: %w", err)
	}
	if err := q.QueryRow(ctx, `INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code) VALUES ($1,$2,$3,'Till 1','REG-01') RETURNING id`,
		o.ID, o.BranchID, o.WarehouseID).Scan(&o.RegisterID); err != nil {
		return o, fmt.Errorf("register: %w", err)
	}
	if err := q.QueryRow(ctx, `INSERT INTO users (organization_id, email, password_hash, full_name) VALUES ($1,$2,'x','Test Cashier') RETURNING id`,
		o.ID, "cashier+"+o.Code+"@test.local").Scan(&o.UserID); err != nil {
		return o, fmt.Errorf("user: %w", err)
	}
	return o, nil
}

// AccountID returns the id of one of the org's chart accounts by number.
func (o Org) AccountID(t testing.TB, number string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := o.q.QueryRow(context.Background(), `SELECT id FROM accounts WHERE organization_id=$1 AND account_number=$2`, o.ID, number).Scan(&id); err != nil {
		t.Fatalf("testdb: account %s: %v", number, err)
	}
	return id
}

// NewCustomer adds a customer to the org.
func (o Org) NewCustomer(t testing.TB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := o.q.QueryRow(context.Background(), `INSERT INTO customers (organization_id, name) VALUES ($1,'Test Customer') RETURNING id`, o.ID).Scan(&id); err != nil {
		t.Fatalf("testdb: customer: %v", err)
	}
	return id
}

// NewVendor adds a vendor to the org.
func (o Org) NewVendor(t testing.TB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := o.q.QueryRow(context.Background(), `INSERT INTO vendors (organization_id, name) VALUES ($1,'Test Vendor') RETURNING id`, o.ID).Scan(&id); err != nil {
		t.Fatalf("testdb: vendor: %v", err)
	}
	return id
}

// NewVariant adds a UOM, a standard product and its variant to the org and returns their ids.
func (o Org) NewVariant(t testing.TB, sku string) (variantID, uomID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var catID, productID uuid.UUID
	must := func(err error, what string) {
		t.Helper()
		if err != nil {
			t.Fatalf("testdb: %s: %v", what, err)
		}
	}
	must(o.q.QueryRow(ctx, `INSERT INTO uom_categories (organization_id, name) VALUES ($1,'Count') RETURNING id`, o.ID).Scan(&catID), "uom category")
	must(o.q.QueryRow(ctx, `INSERT INTO uoms (organization_id, category_id, name, code) VALUES ($1,$2,'Piece','PCS') RETURNING id`, o.ID, catID).Scan(&uomID), "uom")
	must(o.q.QueryRow(ctx, `INSERT INTO products (organization_id, name, base_uom_id) VALUES ($1,$2,$3) RETURNING id`, o.ID, "Product "+sku, uomID).Scan(&productID), "product")
	must(o.q.QueryRow(ctx, `INSERT INTO product_variants (organization_id, product_id, sku, variant_name) VALUES ($1,$2,$3,$3) RETURNING id`, o.ID, productID, sku).Scan(&variantID), "variant")
	return variantID, uomID
}

// deleteOrder lists org-owned tables whose rows must go before their parents (and before the
// accounts/users/customers that restrict deletion). Anything not listed is removed by the
// ON DELETE CASCADE chain when the organization row is deleted.
var deleteOrder = []string{
	"journal_entries",
	"pos_offline_sync_logs",
	"pos_returns",
	"pos_orders",
	"pos_sessions",
	"stock_ledger_entries",
	"stock_batch_movements",
	"stock_batches",
	"credit_notes",
	"delivery_challans",
	"invoice_payments",
	"invoices",
	"proforma_invoices",
	"quotations",
	"debit_notes",
	"vendor_bill_payments",
	"vendor_bills",
	"goods_received_notes",
	"purchase_orders",
	"support_tickets",
	"chat_channels",
	"stock_adjustments",
	"stock_transfers",
	"product_group_items",
	"product_groups",
	"tax_groups",
	"registers",
}

// cleanupOrg deletes everything the organization owns and then verifies nothing remains.
// It is idempotent.
func cleanupOrg(ctx context.Context, q querier, orgID uuid.UUID) error {
	for _, tbl := range deleteOrder {
		// Errors surface through the final delete and the leftover check; a failing early
		// delete must not mask which table is actually left behind.
		_, _ = q.Exec(ctx, `DELETE FROM `+pgx.Identifier{tbl}.Sanitize()+` WHERE organization_id=$1`, orgID)
	}
	var delErr error
	if _, err := q.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID); err != nil {
		delErr = fmt.Errorf("deleting organization: %w", err)
	}
	left, err := leftovers(ctx, q, orgID)
	if err != nil {
		return err
	}
	if len(left) > 0 || delErr != nil {
		return fmt.Errorf("rows left behind: %v (delete error: %v)", left, delErr)
	}
	return nil
}

// leftovers returns "table=count" for every table that still holds rows for the organization
// (the organizations row itself included). Tables are discovered from the catalog, so new
// org-scoped tables are checked automatically.
func leftovers(ctx context.Context, q querier, orgID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT c.table_name FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema=c.table_schema AND t.table_name=c.table_name AND t.table_type='BASE TABLE'
		WHERE c.table_schema='public' AND c.column_name='organization_id' ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("listing org tables: %w", err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var left []string
	for _, tbl := range tables {
		var n int
		if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM `+pgx.Identifier{tbl}.Sanitize()+` WHERE organization_id=$1`, orgID).Scan(&n); err != nil {
			return nil, fmt.Errorf("counting %s: %w", tbl, err)
		}
		if n > 0 {
			left = append(left, fmt.Sprintf("%s=%d", tbl, n))
		}
	}
	var n int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM organizations WHERE id=$1`, orgID).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		left = append(left, fmt.Sprintf("organizations=%d", n))
	}
	return left, nil
}
