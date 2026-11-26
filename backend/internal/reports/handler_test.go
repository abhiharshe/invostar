package reports

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReportsHandlerMock(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	tests := []struct {
		name   string
		path   string
		status int
	}{
		{"Dashboard", "/dashboard", http.StatusOK},
		{"Daily Sales", "/sales/daily", http.StatusOK},
		{"Cashier Z", "/sales/cashier-z", http.StatusOK},
		{"Tender Breakdown", "/sales/tender", http.StatusOK},
		{"Returns", "/sales/returns", http.StatusOK},
		{"Hourly Heatmap", "/sales/hourly-heatmap", http.StatusOK},
		{"AR Aging", "/ar/aging", http.StatusOK},
		{"Customer Statement", "/ar/statement", http.StatusOK},
		{"Sales Funnel", "/ar/funnel", http.StatusOK},
		{"AP Aging", "/ap/aging", http.StatusOK},
		{"3-Way Match", "/ap/3-way-match", http.StatusOK},
		{"Inventory Valuation", "/inventory/valuation", http.StatusOK},
		{"Low Stock", "/inventory/low-stock", http.StatusOK},
		{"Batch Expiry", "/inventory/batch-expiry", http.StatusOK},
		{"ABC Classification", "/inventory/abc", http.StatusOK},
		{"Tax Net Liability", "/tax/net-liability", http.StatusOK},
		{"Profit and Loss", "/financial/pnl", http.StatusOK},
		{"Balance Sheet", "/financial/balance-sheet", http.StatusOK},
		{"Manager Overrides", "/audit/overrides", http.StatusOK},
		{"Cash Drawer Pops", "/audit/cash-drawer", http.StatusOK},
		{"Export CSV", "/export?type=sales&format=csv", http.StatusOK},
		{"Export Thermal", "/export?type=cashier-z&format=thermal", http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != tc.status {
				t.Errorf("%s: expected status %d, got %d", tc.name, tc.status, rr.Code)
			}
		})
	}
}

func TestReportsPostgresIntegration(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Skipf("skipping Postgres integration test: pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping Postgres integration test: ping failed: %v", err)
	}

	var orgID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}

	routes := []string{
		"/dashboard",
		"/sales/daily",
		"/sales/tender",
		"/sales/hourly-heatmap",
		"/ar/aging",
		"/ar/statement",
		"/ar/funnel",
		"/ap/aging",
		"/ap/3-way-match",
		"/inventory/valuation",
		"/inventory/low-stock",
		"/inventory/abc",
		"/tax/net-liability",
		"/financial/pnl",
		"/financial/balance-sheet",
		"/export?type=sales&format=csv",
		"/export?type=cashier-z&format=thermal",
	}

	for _, route := range routes {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		req = req.WithContext(authctx.WithIdentity(req.Context(), testAuth))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("route %s returned %d: %s", route, rr.Code, rr.Body.String())
		}
	}
}
