package testdb

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestCheckURL(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		allowDev bool
		wantErr  string // substring; "" = accepted
	}{
		{"localhost scratch", "postgres://localhost:5432/invostar_test?sslmode=disable", false, ""},
		{"loopback ipv4", "postgres://u:p@127.0.0.1:5432/invostar_test", false, ""},
		{"loopback ipv6", "postgres://u:p@[::1]:5432/invostar_test", false, ""},
		{"unix socket", "postgres:///invostar_test?host=/var/run/postgresql", false, ""},
		{"remote host refused", "postgres://u:p@db.example.com:5432/invostar_test", false, "non-local host"},
		{"remote ip refused", "postgres://u:p@10.0.0.5:5432/invostar_test", false, "non-local host"},
		{"remote host refused even when dev allowed", "postgres://u:p@db.example.com/db_invostar", true, "non-local host"},
		{"dev db refused", "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable", false, "developer database"},
		{"dev db allowed with override", "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable", true, ""},
		{"garbage refused", "://nope", false, "not a valid"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkURL(tc.url, tc.allowDev)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestURLSkipsWhenUnset(t *testing.T) {
	t.Setenv(EnvURL, "")
	var skipped bool
	t.Run("inner", func(t *testing.T) {
		t.Cleanup(func() { skipped = t.Skipped() })
		URL(t)
		t.Error("URL must skip when DATABASE_URL is unset")
	})
	if !skipped {
		t.Fatalf("URL did not skip with DATABASE_URL unset")
	}
}

func TestNewOrgCleanupLeavesNothing(t *testing.T) {
	pool := NewPool(t)
	ctx := context.Background()

	var orgID uuid.UUID
	t.Run("lifecycle", func(t *testing.T) {
		org := NewOrg(t, pool)
		orgID = org.ID

		if org.ID == uuid.Nil || org.BranchID == uuid.Nil || org.WarehouseID == uuid.Nil || org.RegisterID == uuid.Nil || org.UserID == uuid.Nil {
			t.Fatalf("incomplete org: %+v", org)
		}
		var accts int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM accounts WHERE organization_id=$1`, org.ID).Scan(&accts); err != nil {
			t.Fatal(err)
		}
		if accts != len(accounting.StandardChart) {
			t.Fatalf("accounts = %d, want %d", accts, len(accounting.StandardChart))
		}
		if got := org.AccountID(t, accounting.AcctCash); got == uuid.Nil {
			t.Fatal("AccountID returned nil")
		}

		// Data the products of real tests leave behind.
		org.NewCustomer(t)
		org.NewVendor(t)
		org.NewVariant(t, "SKU-TESTDB")
		var jeID uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO journal_entries (organization_id, entry_number, entry_date, reference_type, reference_id)
			VALUES ($1,'JE-T1',CURRENT_DATE,'manual',$2) RETURNING id`, org.ID, uuid.New()).Scan(&jeID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO journal_lines (journal_entry_id, account_id, debit) VALUES ($1,$2,1)`, jeID, org.AccountID(t, accounting.AcctCash)); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO support_tickets (organization_id, ticket_number, title, description, category, source)
			VALUES ($1,'T-1','t','d','c','internal_staff')`, org.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO chat_channels (organization_id, branch_id, name, channel_type) VALUES ($1,$2,'#x','branch')`, org.ID, org.BranchID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO whatsapp_messages (organization_id, direction, recipient_phone, sender_phone, message_body)
			VALUES ($1,'outbound','+1','+2','hi')`, org.ID); err != nil {
			t.Fatal(err)
		}

		// While the org is live the leftover detector must see it (proves the check can fail).
		left, err := leftovers(ctx, pool, org.ID)
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(left, ",")
		for _, want := range []string{"organizations=1", "journal_entries=1", "support_tickets=1", "chat_channels=1", "whatsapp_messages=1"} {
			if !strings.Contains(joined, want) {
				t.Errorf("leftovers %q missing %q", joined, want)
			}
		}
	})

	// The subtest's cleanup has run: nothing may reference the org any more.
	left, err := leftovers(ctx, pool, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("rows left behind after cleanup: %v", left)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM journal_lines jl JOIN accounts a ON a.id=jl.account_id WHERE a.organization_id=$1`, orgID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("journal_lines for deleted org: n=%d err=%v", n, err)
	}
}

func TestNewTxRollsBack(t *testing.T) {
	pool := NewPool(t)
	ctx := context.Background()

	var orgID uuid.UUID
	t.Run("tx", func(t *testing.T) {
		tx, org := NewTx(t)
		orgID = org.ID
		var n int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM accounts WHERE organization_id=$1`, org.ID).Scan(&n); err != nil || n != len(accounting.StandardChart) {
			t.Fatalf("accounts in tx = %d (err %v)", n, err)
		}
		// Invisible outside the transaction while it is open.
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM organizations WHERE id=$1`, org.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("org visible outside tx: n=%d err=%v", n, err)
		}
	})
	left, err := leftovers(ctx, pool, orgID)
	if err != nil || len(left) != 0 {
		t.Fatalf("rows left after rollback: %v (err %v)", left, err)
	}
}

func TestWithIdentity(t *testing.T) {
	pool := NewPool(t)
	org := NewOrg(t, pool)
	id, ok := authctx.FromContext(WithIdentity(context.Background(), org))
	if !ok || id.OrganizationID != org.ID || id.UserID != org.UserID {
		t.Fatalf("identity = %+v ok=%v, want org %s user %s", id, ok, org.ID, org.UserID)
	}
}
