package settings

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zone validation must not depend on the host having tzdata

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
)

// Branding is what the app shell and printed documents need. Every signed-in user of the
// organization may read it (a cashier prints receipts); only settings managers change it.

const maxLogoBytes = 512 * 1024

var (
	logoKinds = map[string]bool{"app": true, "document": true, "receipt": true}
	// SVG is deliberately absent: it can carry script.
	logoTypes   = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}
	dateFormats = map[string]bool{"DD/MM/YYYY": true, "MM/DD/YYYY": true, "YYYY-MM-DD": true, "DD MMM YYYY": true}
	timeFormats = map[string]bool{"12h": true, "24h": true}
	// Preset colours are in frontend/assets/css/main.css.
	colorSchemes = map[string]bool{"plum": true, "blue": true, "teal": true, "indigo": true, "slate": true,
		"navy": true, "violet": true, "berry": true, "cyan": true, "bronze": true, "graphite": true, "orange": true, "custom": true}
	colorModes = map[string]bool{"light": true, "dark": true, "system": true}
	hexColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

type brandingFields struct {
	Address             string `json:"address"`
	Phone               string `json:"phone"`
	Email               string `json:"email"`
	PaymentInstructions string `json:"payment_instructions"`
	Timezone            string `json:"timezone"`
	DateFormat          string `json:"date_format"`
	TimeFormat          string `json:"time_format"`
	// Omitted appearance fields keep what is stored.
	ColorScheme      string `json:"color_scheme,omitempty"`
	PrimaryColor     string `json:"primary_color,omitempty"`
	DefaultColorMode string `json:"default_color_mode,omitempty"`
}

// readableUnderWhite reports whether white button text on the colour has at least 4:1 contrast.
// Keep in step with MIN_CONTRAST in frontend/utils/theme.ts.
func readableUnderWhite(hex string) bool {
	if !hexColor.MatchString(hex) {
		return false
	}
	var lum float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		n, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return false
		}
		c := float64(n) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		lum += weight * c
	}
	return 1.05/(lum+0.05) >= 4.0
}

func (h *Handler) GetBranding(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	out := struct {
		OrganizationName string `json:"organization_name"`
		TaxID            string `json:"tax_id"`
		CurrencyCode     string `json:"currency_code"`
		ReceiptFooter    string `json:"receipt_footer"`
		brandingFields
		Logos map[string]string `json:"logos"`
	}{Logos: map[string]string{}}

	err := h.db.QueryRow(r.Context(), `
		SELECT o.name,
		       COALESCE(NULLIF(o.currency_code, ''), 'USD'),
		       COALESCE(o.settings->>'tax_id', ''),
		       COALESCE(o.settings->>'address', ''),
		       COALESCE(o.settings->>'phone', ''),
		       COALESCE(o.settings->>'email', ''),
		       COALESCE(o.settings->>'payment_instructions', ''),
		       COALESCE(NULLIF(o.settings->>'timezone', ''), 'UTC'),
		       COALESCE(NULLIF(o.settings->>'date_format', ''), 'DD MMM YYYY'),
		       COALESCE(NULLIF(o.settings->>'time_format', ''), '12h'),
		       COALESCE(NULLIF(o.settings->>'color_scheme', ''), 'plum'),
		       COALESCE(o.settings->>'primary_color', ''),
		       COALESCE(NULLIF(o.settings->>'default_color_mode', ''), 'system'),
		       COALESCE((SELECT s.setting_value #>> '{}' FROM system_settings s
		                 WHERE s.organization_id = o.id AND s.branch_id IS NULL AND s.register_id IS NULL
		                   AND s.setting_key = 'pos.receipt_footer_text'), '')
		FROM organizations o
		WHERE o.id = $1
	`, id.OrganizationID).Scan(&out.OrganizationName, &out.CurrencyCode, &out.TaxID, &out.Address, &out.Phone, &out.Email,
		&out.PaymentInstructions, &out.Timezone, &out.DateFormat, &out.TimeFormat,
		&out.ColorScheme, &out.PrimaryColor, &out.DefaultColorMode, &out.ReceiptFooter)
	if err != nil {
		brandingDBError(w, "load branding", err)
		return
	}

	rows, err := h.db.Query(r.Context(),
		`SELECT kind, content_type, data FROM organization_logos WHERE organization_id = $1`, id.OrganizationID)
	if err != nil {
		brandingDBError(w, "load logos", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var kind, contentType string
		var data []byte
		if err := rows.Scan(&kind, &contentType, &data); err != nil {
			brandingDBError(w, "scan logo", err)
			return
		}
		out.Logos[kind] = "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	if err := rows.Err(); err != nil {
		brandingDBError(w, "read logos", err)
		return
	}

	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) UpdateBranding(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req brandingFields
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	invalid := map[string]string{}
	// "Local" loads successfully but means the server's zone, which is not a setting.
	if _, err := time.LoadLocation(req.Timezone); err != nil || req.Timezone == "" || req.Timezone == "Local" {
		invalid["timezone"] = "Choose a valid time zone"
	}
	if !dateFormats[req.DateFormat] {
		invalid["date_format"] = "Unsupported date format"
	}
	if !timeFormats[req.TimeFormat] {
		invalid["time_format"] = "Unsupported time format"
	}
	if req.ColorScheme != "" && !colorSchemes[req.ColorScheme] {
		invalid["color_scheme"] = "Unsupported colour scheme"
	}
	if (req.ColorScheme == "custom" || req.PrimaryColor != "") && !readableUnderWhite(req.PrimaryColor) {
		invalid["primary_color"] = "Choose a colour dark enough for white button text"
	}
	if req.DefaultColorMode != "" && !colorModes[req.DefaultColorMode] {
		invalid["default_color_mode"] = "Unsupported colour mode"
	}
	if len(invalid) > 0 {
		response.ValidationError(w, invalid)
		return
	}

	patch, err := json.Marshal(req)
	if err != nil {
		brandingDBError(w, "encode branding", err)
		return
	}
	if _, err := h.db.Exec(r.Context(), `
		UPDATE organizations SET settings = COALESCE(settings, '{}'::jsonb) || $1::jsonb, updated_at = NOW()
		WHERE id = $2
	`, string(patch), id.OrganizationID); err != nil {
		brandingDBError(w, "save branding", err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Preferences saved"})
}

func (h *Handler) PutLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	kind := chi.URLParam(r, "kind")
	if !logoKinds[kind] {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Unknown logo")
		return
	}

	var req struct {
		DataURL string `json:"data_url"`
	}
	// base64 adds a third; leave room for the prefix and JSON around it.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLogoBytes*4/3+1024)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_LOGO", "Logo must be an image of at most 512 KB")
		return
	}
	_, encoded, found := strings.Cut(req.DataURL, ";base64,")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if !found || err != nil || len(data) == 0 || len(data) > maxLogoBytes {
		response.Error(w, http.StatusBadRequest, "INVALID_LOGO", "Logo must be an image of at most 512 KB")
		return
	}
	// Trust the bytes, not the type the client claims.
	contentType := http.DetectContentType(data)
	if !logoTypes[contentType] {
		response.Error(w, http.StatusBadRequest, "INVALID_LOGO", "Logo must be a PNG, JPEG or WebP image")
		return
	}

	if _, err := h.db.Exec(r.Context(), `
		INSERT INTO organization_logos (organization_id, kind, content_type, data)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id, kind)
		DO UPDATE SET content_type = EXCLUDED.content_type, data = EXCLUDED.data, updated_at = NOW()
	`, id.OrganizationID, kind, contentType, data); err != nil {
		brandingDBError(w, "save logo", err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Logo saved"})
}

func (h *Handler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	tag, err := h.db.Exec(r.Context(),
		`DELETE FROM organization_logos WHERE organization_id = $1 AND kind = $2`,
		id.OrganizationID, chi.URLParam(r, "kind"))
	if err != nil {
		brandingDBError(w, "delete logo", err)
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Logo not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Logo removed"})
}

func brandingDBError(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Organization not found")
		return
	}
	slog.Error("settings: "+what+" failed", slog.String("error", err.Error()))
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not "+what)
}
