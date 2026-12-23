package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type DeliveryChallan struct {
	ID                   uuid.UUID             `json:"id"`
	OrganizationID       uuid.UUID             `json:"organization_id"`
	BranchID             uuid.UUID             `json:"branch_id"`
	BranchName           string                `json:"branch_name,omitempty"`
	WarehouseID          uuid.UUID             `json:"warehouse_id"`
	WarehouseName        string                `json:"warehouse_name,omitempty"`
	ChallanNumber        string                `json:"challan_number"`
	CustomerID           uuid.UUID             `json:"customer_id"`
	CustomerName         string                `json:"customer_name,omitempty"`
	InvoiceID            *uuid.UUID            `json:"invoice_id,omitempty"`
	InvoiceNumber        *string               `json:"invoice_number,omitempty"`
	DriverName           string                `json:"driver_name,omitempty"`
	VehicleNumber        string                `json:"vehicle_number,omitempty"`
	DispatchDate         time.Time             `json:"dispatch_date"`
	DeliveredAt          *time.Time            `json:"delivered_at,omitempty"`
	RecipientName        string                `json:"recipient_name,omitempty"`
	AcknowledgementNotes string                `json:"acknowledgement_notes,omitempty"`
	Status               string                `json:"status"`
	Notes                string                `json:"notes,omitempty"`
	Items                []DeliveryChallanItem `json:"items,omitempty"`
	CreatedAt            time.Time             `json:"created_at"`
}

type DeliveryChallanItem struct {
	ID          uuid.UUID       `json:"id"`
	ChallanID   uuid.UUID       `json:"challan_id"`
	VariantID   uuid.UUID       `json:"variant_id"`
	SKU         string          `json:"sku,omitempty"`
	ProductName string          `json:"product_name,omitempty"`
	UOMID       uuid.UUID       `json:"uom_id"`
	UOMCode     string          `json:"uom_code,omitempty"`
	Quantity    decimal.Decimal `json:"quantity"`
	Notes       string          `json:"notes,omitempty"`
}

func (h *Handler) ListChallans(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.JSON(w, http.StatusOK, []DeliveryChallan{})
		return
	}
	orgID := getOrganizationID(r)
	rows, err := h.db.Query(r.Context(), `
		SELECT dc.id, dc.organization_id, dc.branch_id, COALESCE(b.name, ''),
		       dc.warehouse_id, COALESCE(w.name, ''), dc.challan_number,
		       dc.customer_id, COALESCE(c.name, ''), dc.invoice_id, i.invoice_number,
		       COALESCE(dc.driver_name, ''), COALESCE(dc.vehicle_number, ''),
		       dc.dispatch_date, dc.delivered_at, COALESCE(dc.recipient_name, ''),
		       COALESCE(dc.acknowledgement_notes, ''), dc.status, COALESCE(dc.notes, ''), dc.created_at
		FROM delivery_challans dc
		JOIN customers c ON c.id = dc.customer_id AND c.organization_id = dc.organization_id
		JOIN branches b ON b.id = dc.branch_id AND b.organization_id = dc.organization_id
		JOIN warehouses w ON w.id = dc.warehouse_id AND w.organization_id = dc.organization_id
		LEFT JOIN invoices i ON i.id = dc.invoice_id AND i.organization_id = dc.organization_id
		WHERE dc.organization_id = $1
		ORDER BY dc.created_at DESC
	`, orgID)
	if err != nil {
		slog.Error("listing delivery challans", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load delivery challans")
		return
	}
	defer rows.Close()

	out := make([]DeliveryChallan, 0)
	for rows.Next() {
		var dc DeliveryChallan
		if err := rows.Scan(
			&dc.ID, &dc.OrganizationID, &dc.BranchID, &dc.BranchName,
			&dc.WarehouseID, &dc.WarehouseName, &dc.ChallanNumber,
			&dc.CustomerID, &dc.CustomerName, &dc.InvoiceID, &dc.InvoiceNumber,
			&dc.DriverName, &dc.VehicleNumber,
			&dc.DispatchDate, &dc.DeliveredAt, &dc.RecipientName,
			&dc.AcknowledgementNotes, &dc.Status, &dc.Notes, &dc.CreatedAt,
		); err != nil {
			slog.Error("scanning delivery challan", "error", err)
			continue
		}
		out = append(out, dc)
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateChallan(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	var req struct {
		BranchID      uuid.UUID  `json:"branch_id"`
		WarehouseID   uuid.UUID  `json:"warehouse_id"`
		CustomerID    uuid.UUID  `json:"customer_id"`
		InvoiceID     *uuid.UUID `json:"invoice_id,omitempty"`
		DriverName    string     `json:"driver_name"`
		VehicleNumber string     `json:"vehicle_number"`
		DispatchDate  string     `json:"dispatch_date"`
		Notes         string     `json:"notes"`
		Items         []struct {
			VariantID uuid.UUID       `json:"variant_id"`
			UOMID     uuid.UUID       `json:"uom_id"`
			Quantity  decimal.Decimal `json:"quantity"`
			Notes     string          `json:"notes"`
		} `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if req.CustomerID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "CUSTOMER_REQUIRED", "customer_id is required")
		return
	}

	dispatchDate := time.Now().UTC()
	if strings.TrimSpace(req.DispatchDate) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.DispatchDate))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_DATE", "dispatch_date must be YYYY-MM-DD")
			return
		}
		dispatchDate = parsed
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	if err := requireCustomer(ctx, tx, orgID, req.CustomerID); err != nil {
		writeLookupError(w, err, "checking challan customer", "organization_id", orgID)
		return
	}
	branchID, err := resolveBranch(ctx, tx, orgID, req.BranchID)
	if err != nil {
		writeLookupError(w, err, "resolving challan branch", "organization_id", orgID)
		return
	}
	warehouseID, err := resolveWarehouse(ctx, tx, orgID, req.WarehouseID)
	if err != nil {
		writeLookupError(w, err, "resolving challan warehouse", "organization_id", orgID)
		return
	}

	if req.InvoiceID != nil {
		var invCust uuid.UUID
		err := tx.QueryRow(ctx, `SELECT customer_id FROM invoices WHERE id = $1 AND organization_id = $2`, *req.InvoiceID, orgID).Scan(&invCust)
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusUnprocessableEntity, "INVOICE_NOT_FOUND", "The linked invoice does not exist")
			return
		}
		if err != nil {
			writeLookupError(w, err, "checking challan invoice", "organization_id", orgID)
			return
		}
		if invCust != req.CustomerID {
			response.Error(w, http.StatusUnprocessableEntity, "CUSTOMER_MISMATCH", "Invoice belongs to a different customer")
			return
		}
	}

	items := make([]DeliveryChallanItem, 0, len(req.Items))
	if len(req.Items) == 0 && req.InvoiceID != nil {
		rows, err := tx.Query(ctx, `SELECT variant_id, uom_id, quantity FROM invoice_items WHERE invoice_id = $1`, *req.InvoiceID)
		if err != nil {
			writeLookupError(w, err, "loading invoice lines for challan", "invoice_id", *req.InvoiceID)
			return
		}
		for rows.Next() {
			var it DeliveryChallanItem
			if err := rows.Scan(&it.VariantID, &it.UOMID, &it.Quantity); err != nil {
				rows.Close()
				writeLookupError(w, err, "scanning invoice line for challan", "invoice_id", *req.InvoiceID)
				return
			}
			it.ID = uuid.New()
			items = append(items, it)
		}
		rows.Close()
	} else {
		for _, raw := range req.Items {
			if raw.Quantity.LessThanOrEqual(decimal.Zero) {
				response.Error(w, http.StatusBadRequest, "INVALID_QUANTITY", "Every challan line needs a positive quantity")
				return
			}
			uomID, err := resolveLineRefs(ctx, tx, orgID, raw.VariantID, raw.UOMID)
			if err != nil {
				writeLookupError(w, err, "validating challan line", "organization_id", orgID)
				return
			}
			items = append(items, DeliveryChallanItem{
				ID:        uuid.New(),
				VariantID: raw.VariantID,
				UOMID:     uomID,
				Quantity:  raw.Quantity,
				Notes:     strings.TrimSpace(raw.Notes),
			})
		}
	}
	if len(items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ITEMS", "Delivery challan requires at least one item")
		return
	}

	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqDeliveryChallan)
	if err != nil {
		slog.Error("numbering delivery challan", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number delivery challan")
		return
	}
	challanNum := fmt.Sprintf("DC-%s-%04d", time.Now().Format("20060102"), seq)
	challanID := uuid.New()

	var createdAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO delivery_challans (
			id, organization_id, branch_id, warehouse_id, challan_number,
			customer_id, invoice_id, driver_name, vehicle_number, dispatch_date,
			status, notes, created_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, NULLIF($8, ''), NULLIF($9, ''), $10,
			'draft', NULLIF($11, ''), NOW()
		) RETURNING created_at
	`, challanID, orgID, branchID, warehouseID, challanNum,
		req.CustomerID, req.InvoiceID, strings.TrimSpace(req.DriverName), strings.TrimSpace(req.VehicleNumber),
		dispatchDate, strings.TrimSpace(req.Notes)).Scan(&createdAt)
	if err != nil {
		slog.Error("inserting delivery challan", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create delivery challan")
		return
	}

	for i := range items {
		items[i].ChallanID = challanID
		if _, err := tx.Exec(ctx, `
			INSERT INTO delivery_challan_items (id, challan_id, variant_id, uom_id, quantity, notes, created_at)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NOW())
		`, items[i].ID, challanID, items[i].VariantID, items[i].UOMID, items[i].Quantity, items[i].Notes); err != nil {
			slog.Error("inserting delivery challan item", "error", err, "challan_id", challanID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save delivery challan items")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit delivery challan")
		return
	}

	response.JSON(w, http.StatusCreated, DeliveryChallan{
		ID:             challanID,
		OrganizationID: orgID,
		BranchID:       branchID,
		WarehouseID:    warehouseID,
		ChallanNumber:  challanNum,
		CustomerID:     req.CustomerID,
		InvoiceID:      req.InvoiceID,
		DriverName:     strings.TrimSpace(req.DriverName),
		VehicleNumber:  strings.TrimSpace(req.VehicleNumber),
		DispatchDate:   dispatchDate,
		Status:         "draft",
		Notes:          strings.TrimSpace(req.Notes),
		Items:          items,
		CreatedAt:      createdAt,
	})
}

func (h *Handler) GetChallan(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid challan ID")
		return
	}
	orgID := getOrganizationID(r)
	var dc DeliveryChallan
	err = h.db.QueryRow(r.Context(), `
		SELECT dc.id, dc.organization_id, dc.branch_id, COALESCE(b.name, ''),
		       dc.warehouse_id, COALESCE(w.name, ''), dc.challan_number,
		       dc.customer_id, COALESCE(c.name, ''), dc.invoice_id, i.invoice_number,
		       COALESCE(dc.driver_name, ''), COALESCE(dc.vehicle_number, ''),
		       dc.dispatch_date, dc.delivered_at, COALESCE(dc.recipient_name, ''),
		       COALESCE(dc.acknowledgement_notes, ''), dc.status, COALESCE(dc.notes, ''), dc.created_at
		FROM delivery_challans dc
		JOIN customers c ON c.id = dc.customer_id AND c.organization_id = dc.organization_id
		JOIN branches b ON b.id = dc.branch_id AND b.organization_id = dc.organization_id
		JOIN warehouses w ON w.id = dc.warehouse_id AND w.organization_id = dc.organization_id
		LEFT JOIN invoices i ON i.id = dc.invoice_id AND i.organization_id = dc.organization_id
		WHERE dc.id = $1 AND dc.organization_id = $2
	`, cid, orgID).Scan(
		&dc.ID, &dc.OrganizationID, &dc.BranchID, &dc.BranchName,
		&dc.WarehouseID, &dc.WarehouseName, &dc.ChallanNumber,
		&dc.CustomerID, &dc.CustomerName, &dc.InvoiceID, &dc.InvoiceNumber,
		&dc.DriverName, &dc.VehicleNumber,
		&dc.DispatchDate, &dc.DeliveredAt, &dc.RecipientName,
		&dc.AcknowledgementNotes, &dc.Status, &dc.Notes, &dc.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Delivery challan not found")
		return
	}
	if err != nil {
		slog.Error("loading delivery challan", "error", err, "challan_id", cid)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load delivery challan")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT dci.id, dci.challan_id, dci.variant_id, COALESCE(pv.sku, ''),
		       COALESCE(p.name, ''), dci.uom_id, COALESCE(u.code, 'PCS'),
		       dci.quantity, COALESCE(dci.notes, '')
		FROM delivery_challan_items dci
		JOIN product_variants pv ON pv.id = dci.variant_id
		JOIN products p ON p.id = pv.product_id
		JOIN uoms u ON u.id = dci.uom_id
		WHERE dci.challan_id = $1
		ORDER BY dci.created_at ASC
	`, cid)
	if err != nil {
		slog.Error("loading delivery challan items", "error", err, "challan_id", cid)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load challan items")
		return
	}
	defer rows.Close()

	dc.Items = make([]DeliveryChallanItem, 0)
	for rows.Next() {
		var it DeliveryChallanItem
		if err := rows.Scan(&it.ID, &it.ChallanID, &it.VariantID, &it.SKU, &it.ProductName, &it.UOMID, &it.UOMCode, &it.Quantity, &it.Notes); err == nil {
			dc.Items = append(dc.Items, it)
		}
	}
	response.JSON(w, http.StatusOK, dc)
}

func (h *Handler) DispatchChallan(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid challan ID")
		return
	}
	var req struct {
		DriverName    string `json:"driver_name"`
		VehicleNumber string `json:"vehicle_number"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM delivery_challans WHERE id = $1 AND organization_id = $2 FOR UPDATE`, cid, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Delivery challan not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load delivery challan")
		return
	}
	if status != "draft" {
		response.Error(w, http.StatusConflict, "INVALID_TRANSITION", "Only draft delivery challans can be dispatched")
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE delivery_challans
		SET status = 'dispatched',
		    driver_name = COALESCE(NULLIF($3, ''), driver_name),
		    vehicle_number = COALESCE(NULLIF($4, ''), vehicle_number)
		WHERE id = $1 AND organization_id = $2
	`, cid, orgID, strings.TrimSpace(req.DriverName), strings.TrimSpace(req.VehicleNumber)); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to dispatch delivery challan")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit dispatch")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"id": cid, "status": "dispatched"})
}

func (h *Handler) DeliverChallan(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid challan ID")
		return
	}
	var req struct {
		RecipientName        string `json:"recipient_name"`
		AcknowledgementNotes string `json:"acknowledgement_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.RecipientName) == "" {
		response.Error(w, http.StatusBadRequest, "RECIPIENT_REQUIRED", "recipient_name is required for delivery acknowledgement")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM delivery_challans WHERE id = $1 AND organization_id = $2 FOR UPDATE`, cid, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Delivery challan not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load delivery challan")
		return
	}
	if status != "dispatched" {
		response.Error(w, http.StatusConflict, "INVALID_TRANSITION", "Only dispatched delivery challans can be marked delivered")
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE delivery_challans
		SET status = 'delivered',
		    recipient_name = $3,
		    acknowledgement_notes = NULLIF($4, ''),
		    delivered_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, cid, orgID, strings.TrimSpace(req.RecipientName), strings.TrimSpace(req.AcknowledgementNotes)); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to acknowledge delivery")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit delivery")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"id": cid, "status": "delivered"})
}

func (h *Handler) CancelChallan(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid challan ID")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM delivery_challans WHERE id = $1 AND organization_id = $2 FOR UPDATE`, cid, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Delivery challan not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load delivery challan")
		return
	}
	if status != "draft" && status != "dispatched" {
		response.Error(w, http.StatusConflict, "INVALID_TRANSITION", "Delivered or already cancelled challans cannot be cancelled")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE delivery_challans SET status = 'cancelled' WHERE id = $1 AND organization_id = $2`, cid, orgID); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to cancel delivery challan")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit cancellation")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"id": cid, "status": "cancelled"})
}
