package settings_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestBrandingAndLogosPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	router := settings.NewHandler(pool, nil).Routes()

	call := func(o testdb.Org, method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		id := o.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}
	want := func(rr *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rr.Code != code {
			t.Fatalf("%s: want %d, got %d %s", what, code, rr.Code, rr.Body.String())
		}
	}
	type branding struct {
		Data struct {
			Address    string            `json:"address"`
			Timezone   string            `json:"timezone"`
			DateFormat string            `json:"date_format"`
			Logos      map[string]string `json:"logos"`

			ColorScheme      string `json:"color_scheme"`
			PrimaryColor     string `json:"primary_color"`
			DefaultColorMode string `json:"default_color_mode"`
		} `json:"data"`
	}
	read := func(o testdb.Org) branding {
		rr := call(o, http.MethodGet, "/branding", nil)
		want(rr, http.StatusOK, "get branding")
		var b branding
		if err := json.Unmarshal(rr.Body.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	dataURL := func(b []byte) map[string]any {
		return map[string]any{"data_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)}
	}
	png := []byte("\x89PNG\r\n\x1a\n0000")

	prefs := map[string]any{"address": "1 High St", "timezone": "Asia/Kolkata", "date_format": "DD/MM/YYYY", "time_format": "24h"}
	want(call(org, http.MethodPut, "/branding", prefs), http.StatusOK, "save preferences")
	for _, bad := range []string{"Mars/Olympus", "Local", ""} {
		p := map[string]any{"timezone": bad, "date_format": "DD/MM/YYYY", "time_format": "24h"}
		if rr := call(org, http.MethodPut, "/branding", p); rr.Code < 400 || rr.Code >= 500 {
			t.Fatalf("timezone %q accepted: %d", bad, rr.Code)
		}
	}

	if d := read(org).Data; d.ColorScheme != "plum" || d.DefaultColorMode != "system" {
		t.Fatalf("appearance defaults: %+v", d)
	}
	appearance := func(extra map[string]any) map[string]any {
		p := map[string]any{"address": "1 High St", "timezone": "Asia/Kolkata", "date_format": "DD/MM/YYYY", "time_format": "24h"}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	want(call(org, http.MethodPut, "/branding", appearance(map[string]any{
		"color_scheme": "custom", "primary_color": "#1d4ed8", "default_color_mode": "dark",
	})), http.StatusOK, "save appearance")
	for _, bad := range []map[string]any{
		{"color_scheme": "neon"},
		{"color_scheme": "custom"},
		{"color_scheme": "custom", "primary_color": "#ffeb3b"},
		{"color_scheme": "custom", "primary_color": "red; x:y"},
		{"default_color_mode": "sepia"},
	} {
		if rr := call(org, http.MethodPut, "/branding", appearance(bad)); rr.Code < 400 || rr.Code >= 500 {
			t.Fatalf("appearance %v accepted: %d", bad, rr.Code)
		}
	}
	// 4.34:1 against white: allowed by the 4:1 limit.
	third := testdb.NewOrg(t, pool)
	want(call(third, http.MethodPut, "/branding", appearance(map[string]any{"color_scheme": "orange"})), http.StatusOK, "orange preset")
	want(call(third, http.MethodPut, "/branding", appearance(map[string]any{"color_scheme": "custom", "primary_color": "#d54b01"})), http.StatusOK, "4.34:1 custom colour")
	want(call(org, http.MethodPut, "/branding", prefs), http.StatusOK, "save without appearance")
	if d := read(org).Data; d.ColorScheme != "custom" || d.PrimaryColor != "#1d4ed8" || d.DefaultColorMode != "dark" {
		t.Fatalf("appearance not kept: %+v", d)
	}
	if d := read(other).Data; d.ColorScheme != "plum" || d.PrimaryColor != "" {
		t.Fatalf("another organization sees this appearance: %+v", d)
	}

	want(call(org, http.MethodPut, "/branding/logos/document", dataURL(png)), http.StatusOK, "upload")
	want(call(org, http.MethodPut, "/branding/logos/document", dataURL([]byte("<svg onload=alert(1)>"))), http.StatusBadRequest, "svg")
	want(call(org, http.MethodPut, "/branding/logos/document", dataURL(append(png, make([]byte, 600*1024)...))), http.StatusBadRequest, "too large")
	want(call(org, http.MethodPut, "/branding/logos/favicon", dataURL(png)), http.StatusNotFound, "unknown kind")

	got := read(org).Data
	if got.Address != "1 High St" || got.Timezone != "Asia/Kolkata" || got.DateFormat != "DD/MM/YYYY" || got.Logos["document"] != dataURL(png)["data_url"] {
		t.Fatalf("saved branding not returned: %+v", got)
	}
	if o := read(other).Data; o.Address != "" || len(o.Logos) != 0 || o.Timezone != "UTC" {
		t.Fatalf("another organization sees this branding: %+v", o)
	}

	// Editing the profile without a time zone keeps the one chosen in preferences.
	want(call(org, http.MethodPut, "/organization", map[string]any{"name": "Renamed", "fiscal_year_start_month": 4}), http.StatusOK, "profile")
	if got := read(org).Data; got.Timezone != "Asia/Kolkata" || got.Address != "1 High St" {
		t.Fatalf("profile update clobbered preferences: %+v", got)
	}

	want(call(other, http.MethodDelete, "/branding/logos/document", nil), http.StatusNotFound, "cross-tenant delete")
	want(call(org, http.MethodDelete, "/branding/logos/document", nil), http.StatusOK, "delete")
}
