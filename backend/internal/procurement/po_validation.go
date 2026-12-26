package procurement

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// poError is a purchase order problem to show the client.
type poError struct {
	status        int
	code, message string
}

func (e *poError) Error() string { return e.message }

func writePOError(w http.ResponseWriter, err error, orgID uuid.UUID) {
	var pe *poError
	if errors.As(err, &pe) {
		response.Error(w, pe.status, pe.code, pe.message)
		return
	}
	slog.Error("validating purchase order", "error", err, "organization_id", orgID)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to validate purchase order")
}

// checkPOParties requires a vendor and an active warehouse of the organization. A missing one is
// refused, never guessed: the order would go to the wrong supplier or stock location.
func checkPOParties(ctx context.Context, tx pgx.Tx, orgID, vendorID, warehouseID uuid.UUID) error {
	var vendorOK, warehouseOK bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM vendors WHERE id = $1 AND organization_id = $3),
		       EXISTS (SELECT 1 FROM warehouses WHERE id = $2 AND organization_id = $3 AND is_active = TRUE)
	`, vendorID, warehouseID, orgID).Scan(&vendorOK, &warehouseOK); err != nil {
		return err
	}
	switch {
	case vendorID == uuid.Nil:
		return &poError{http.StatusUnprocessableEntity, "VENDOR_REQUIRED", "A vendor is required"}
	case !vendorOK:
		return &poError{http.StatusUnprocessableEntity, "VENDOR_NOT_FOUND", "The selected vendor does not exist"}
	case warehouseID == uuid.Nil:
		return &poError{http.StatusUnprocessableEntity, "WAREHOUSE_REQUIRED", "A warehouse is required"}
	case !warehouseOK:
		return &poError{http.StatusUnprocessableEntity, "WAREHOUSE_NOT_FOUND", "The selected warehouse does not exist or is inactive"}
	}
	return nil
}

// resolvePOLine checks one requested line against the organization's catalog and fills in its SKU,
// name and, when none was sent, the product's own base unit. LineTotal is left to the caller.
func resolvePOLine(ctx context.Context, tx pgx.Tx, orgID, poID uuid.UUID, it CreatePOLineItem) (PurchaseOrderItem, error) {
	none := PurchaseOrderItem{}
	if !it.QuantityOrdered.IsPositive() {
		return none, &poError{http.StatusBadRequest, "INVALID_QUANTITY", "Ordered quantity must be greater than zero"}
	}
	if it.UnitCost.IsNegative() {
		return none, &poError{http.StatusBadRequest, "INVALID_COST", "Unit cost cannot be negative"}
	}
	if it.VariantID == uuid.Nil {
		return none, &poError{http.StatusUnprocessableEntity, "VARIANT_REQUIRED", "Every PO line item requires a product variant"}
	}

	line := PurchaseOrderItem{
		ID:                  uuid.New(),
		PurchaseOrderID:     poID,
		VariantID:           it.VariantID,
		UOMConversionFactor: it.UOMConversionFactor,
		QuantityOrdered:     it.QuantityOrdered,
		QuantityReceived:    decimal.Zero,
		UnitCost:            it.UnitCost,
	}
	if !line.UOMConversionFactor.IsPositive() {
		line.UOMConversionFactor = decimal.NewFromInt(1)
	}

	var baseUOM uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT p.base_uom_id, pv.sku, p.name
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id AND p.organization_id = pv.organization_id
		WHERE pv.id = $1 AND pv.organization_id = $2
	`, it.VariantID, orgID).Scan(&baseUOM, &line.SKU, &line.ProductName)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, &poError{http.StatusUnprocessableEntity, "VARIANT_NOT_FOUND", "A selected product variant does not exist"}
	}
	if err != nil {
		return none, err
	}

	line.UOMID = it.UOMID
	if line.UOMID == uuid.Nil {
		line.UOMID = baseUOM
	}
	err = tx.QueryRow(ctx, `SELECT code FROM uoms WHERE id = $1 AND organization_id = $2`, line.UOMID, orgID).Scan(&line.UOMCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, &poError{http.StatusUnprocessableEntity, "UOM_NOT_FOUND", "A selected unit of measure does not exist"}
	}
	return line, err
}
