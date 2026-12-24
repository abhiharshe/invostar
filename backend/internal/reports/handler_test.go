package reports

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestReportsHandlerMock(t *testing.T) {
	h := NewHandler(nil, mockAuth)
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
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{IsSuperadmin: true,
		OrganizationID: org.ID,
		UserID:         org.UserID,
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
