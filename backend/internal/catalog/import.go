package catalog

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ImportRowError holds validation or processing error information for a specific row in the CSV.
type ImportRowError struct {
	Row     int    `json:"row"`
	Column  string `json:"column,omitempty"`
	Message string `json:"message"`
}

// ImportSummary provides metrics and results of the CSV/Excel bulk import operation.
type ImportSummary struct {
	TotalRows     int                   `json:"total_rows"`
	ImportedCount int                   `json:"imported_count"`
	FailedCount   int                   `json:"failed_count"`
	DryRun        bool                  `json:"dry_run"`
	Errors        []ImportRowError      `json:"errors"`
	ImportedItems []ImportedProductItem `json:"imported_items,omitempty"`
}

// ImportedProductItem is a brief DTO for successfully imported items in the response summary.
type ImportedProductItem struct {
	ID          uuid.UUID       `json:"id"`
	SKU         string          `json:"sku"`
	Name        string          `json:"name"`
	Category    string          `json:"category"`
	ProductType string          `json:"product_type"`
	RetailPrice decimal.Decimal `json:"retail_price"`
	Stock       decimal.Decimal `json:"stock"`
}

// DownloadImportTemplate streams a standardized CSV template for bulk product import.
func (h *Handler) DownloadImportTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="invostar_products_template.csv"`)

	csvWriter := csv.NewWriter(w)
	header := []string{
		"Name", "SKU", "Barcode", "Category", "Brand",
		"ProductType", "BaseUOM", "RetailPrice", "CostPrice",
		"InitialStock", "WarehouseCode", "Description",
	}
	_ = csvWriter.Write(header)

	sample1 := []string{
		"Logitech Wireless Mouse", "LOG-WM-001", "8901234567890", "Electronics", "Logitech",
		"standard", "PCS", "45.00", "28.50", "50", "WH-MAIN", "Rechargeable wireless ergonomic mouse",
	}
	sample2 := []string{
		"Tactile Gaming Keyboard", "LOG-KB-002", "8901234567891", "Electronics", "Logitech",
		"standard", "PCS", "89.99", "55.00", "25", "WH-MAIN", "RGB mechanical switch gaming keyboard",
	}
	sample3 := []string{
		"Standard Device Service", "SRV-REP-001", "", "Services", "",
		"service", "HRS", "35.00", "0.00", "0", "", "Hourly technical maintenance service",
	}

	_ = csvWriter.Write(sample1)
	_ = csvWriter.Write(sample2)
	_ = csvWriter.Write(sample3)
	csvWriter.Flush()
}

// ImportProducts handles bulk upload and parsing of products from CSV format.
func (h *Handler) ImportProducts(w http.ResponseWriter, r *http.Request) {
	dryRun := strings.EqualFold(r.URL.Query().Get("dry_run"), "true")

	// Read input bytes from multipart form file, body, or JSON payload
	var csvData []byte
	contentType := r.Header.Get("Content-Type")

	if strings.HasPrefix(contentType, "multipart/form-data") {
		// Limit upload size to 10MB
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_FORM", "Could not parse multipart form: "+err.Error())
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			file, _, err = r.FormFile("csv")
		}
		if err != nil {
			response.Error(w, http.StatusBadRequest, "MISSING_FILE", "A CSV file must be provided under field 'file' or 'csv'")
			return
		}
		defer file.Close()
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, file); err != nil {
			response.Error(w, http.StatusInternalServerError, "READ_ERROR", "Failed to read uploaded file")
			return
		}
		csvData = buf.Bytes()
	} else if strings.HasPrefix(contentType, "application/json") {
		var req struct {
			CSVData string `json:"csv_data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON request body")
			return
		}
		csvData = []byte(req.CSVData)
	} else {
		// Direct text/csv or raw stream
		data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "READ_ERROR", "Failed to read request body")
			return
		}
		csvData = data
	}

	// Strip UTF-8 BOM if present
	csvData = bytes.TrimPrefix(csvData, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(csvData)) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_DATA", "Uploaded CSV content is empty")
		return
	}

	// Parse CSV
	reader := csv.NewReader(bytes.NewReader(csvData))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1 // Allow variable fields, we will validate headers

	records, err := reader.ReadAll()
	if err != nil {
		response.Error(w, http.StatusBadRequest, "CSV_PARSE_ERROR", fmt.Sprintf("Malformed CSV syntax: %v", err))
		return
	}

	if len(records) < 2 {
		response.Error(w, http.StatusBadRequest, "NO_DATA_ROWS", "CSV must contain a header row and at least one data row")
		return
	}

	// Map headers
	headers := records[0]
	headerMap := make(map[string]int)
	for i, hName := range headers {
		norm := strings.ToLower(strings.TrimSpace(hName))
		norm = strings.ReplaceAll(norm, "_", "")
		norm = strings.ReplaceAll(norm, " ", "")
		headerMap[norm] = i
	}

	// Helper to find column index from aliases
	getCol := func(aliases ...string) int {
		for _, a := range aliases {
			norm := strings.ToLower(strings.TrimSpace(a))
			norm = strings.ReplaceAll(norm, "_", "")
			norm = strings.ReplaceAll(norm, " ", "")
			if idx, ok := headerMap[norm]; ok {
				return idx
			}
		}
		return -1
	}

	idxName := getCol("name", "productname", "itemname")
	if idxName == -1 {
		response.Error(w, http.StatusBadRequest, "MISSING_HEADER", "CSV must contain a 'Name' or 'Product Name' column")
		return
	}

	idxSKU := getCol("sku", "itemcode", "productcode")
	idxBarcode := getCol("barcode", "upc", "ean")
	idxCategory := getCol("category", "categoryname", "categorycode")
	idxBrand := getCol("brand", "brandname")
	idxProductType := getCol("producttype", "type")
	idxBaseUOM := getCol("baseuom", "uom", "unit")
	idxRetailPrice := getCol("retailprice", "price", "sellingprice")
	idxCostPrice := getCol("costprice", "cost")
	idxInitialStock := getCol("initialstock", "stock", "quantity", "qty")
	idxWarehouse := getCol("warehousecode", "warehouse", "location")
	idxDescription := getCol("description", "desc")

	summary := ImportSummary{
		TotalRows:     len(records) - 1,
		ImportedCount: 0,
		FailedCount:   0,
		DryRun:        dryRun,
		Errors:        make([]ImportRowError, 0),
		ImportedItems: make([]ImportedProductItem, 0),
	}

	// Row parsed data structure
	type ParsedRow struct {
		RowNumber    int
		Name         string
		SKU          string
		Barcode      string
		Category     string
		Brand        string
		ProductType  string
		BaseUOM      string
		RetailPrice  decimal.Decimal
		CostPrice    decimal.Decimal
		InitialStock decimal.Decimal
		Warehouse    string
		Description  string
	}

	parsedRows := make([]ParsedRow, 0, len(records)-1)

	for rowIdx := 1; rowIdx < len(records); rowIdx++ {
		row := records[rowIdx]

		// Skip completely blank rows
		allEmpty := true
		for _, cell := range row {
			if strings.TrimSpace(cell) != "" {
				allEmpty = false
				break
			}
		}
		if allEmpty {
			continue
		}

		getCell := func(colIdx int) string {
			if colIdx >= 0 && colIdx < len(row) {
				return strings.TrimSpace(row[colIdx])
			}
			return ""
		}

		name := getCell(idxName)
		if name == "" {
			summary.Errors = append(summary.Errors, ImportRowError{
				Row:     rowIdx + 1,
				Column:  "Name",
				Message: "Product name is required",
			})
			summary.FailedCount++
			continue
		}

		sku := getCell(idxSKU)
		if sku == "" {
			sku = fmt.Sprintf("SKU-%d-%d", time.Now().Unix()%100000, rowIdx)
		}

		barcode := getCell(idxBarcode)
		category := getCell(idxCategory)
		brand := getCell(idxBrand)

		prodType := strings.ToLower(getCell(idxProductType))
		if prodType == "" {
			prodType = "standard"
		}
		if prodType != "standard" && prodType != "service" && prodType != "composite" {
			prodType = "standard"
		}

		baseUOM := strings.ToUpper(getCell(idxBaseUOM))
		if baseUOM == "" {
			baseUOM = "PCS"
		}

		var retailPrice decimal.Decimal
		rpStr := getCell(idxRetailPrice)
		if rpStr != "" {
			rpStr = strings.ReplaceAll(rpStr, "$", "")
			rpStr = strings.ReplaceAll(rpStr, ",", "")
			d, err := decimal.NewFromString(rpStr)
			if err != nil || d.IsNegative() {
				summary.Errors = append(summary.Errors, ImportRowError{
					Row:     rowIdx + 1,
					Column:  "RetailPrice",
					Message: fmt.Sprintf("Invalid retail price: %q", rpStr),
				})
				summary.FailedCount++
				continue
			}
			retailPrice = d
		}

		var costPrice decimal.Decimal
		cpStr := getCell(idxCostPrice)
		if cpStr != "" {
			cpStr = strings.ReplaceAll(cpStr, "$", "")
			cpStr = strings.ReplaceAll(cpStr, ",", "")
			d, err := decimal.NewFromString(cpStr)
			if err != nil || d.IsNegative() {
				summary.Errors = append(summary.Errors, ImportRowError{
					Row:     rowIdx + 1,
					Column:  "CostPrice",
					Message: fmt.Sprintf("Invalid cost price: %q", cpStr),
				})
				summary.FailedCount++
				continue
			}
			costPrice = d
		}

		var initialStock decimal.Decimal
		isStr := getCell(idxInitialStock)
		if isStr != "" && prodType != "service" {
			isStr = strings.ReplaceAll(isStr, ",", "")
			d, err := decimal.NewFromString(isStr)
			if err != nil || d.IsNegative() {
				summary.Errors = append(summary.Errors, ImportRowError{
					Row:     rowIdx + 1,
					Column:  "InitialStock",
					Message: fmt.Sprintf("Invalid initial stock: %q", isStr),
				})
				summary.FailedCount++
				continue
			}
			initialStock = d
		}

		parsedRows = append(parsedRows, ParsedRow{
			RowNumber:    rowIdx + 1,
			Name:         name,
			SKU:          sku,
			Barcode:      barcode,
			Category:     category,
			Brand:        brand,
			ProductType:  prodType,
			BaseUOM:      baseUOM,
			RetailPrice:  retailPrice,
			CostPrice:    costPrice,
			InitialStock: initialStock,
			Warehouse:    getCell(idxWarehouse),
			Description:  getCell(idxDescription),
		})
	}

	if dryRun {
		// Just simulate result
		for _, pr := range parsedRows {
			summary.ImportedCount++
			summary.ImportedItems = append(summary.ImportedItems, ImportedProductItem{
				ID:          uuid.New(),
				SKU:         pr.SKU,
				Name:        pr.Name,
				Category:    pr.Category,
				ProductType: pr.ProductType,
				RetailPrice: pr.RetailPrice,
				Stock:       pr.InitialStock,
			})
		}
		response.JSON(w, http.StatusOK, summary)
		return
	}

	// Live PostgreSQL Ingestion
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()

		id, hasAuth := authctx.FromContext(ctx)
		if !hasAuth || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		for _, pr := range parsedRows {
			err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
				// 1. Resolve or auto-create Category
				var categoryID *uuid.UUID
				if pr.Category != "" {
					var catID uuid.UUID
					err := tx.QueryRow(ctx, `
						SELECT id FROM categories
						WHERE organization_id = $1 AND (UPPER(code) = UPPER($2) OR UPPER(name) = UPPER($2))
						LIMIT 1
					`, orgID, pr.Category).Scan(&catID)
					if err != nil {
						// Auto-create category
						catID = uuid.New()
						catCode := strings.ToUpper(strings.ReplaceAll(pr.Category, " ", "-"))
						if len(catCode) > 50 {
							catCode = catCode[:50]
						}
						_, insertErr := tx.Exec(ctx, `
							INSERT INTO categories (id, organization_id, name, code, is_active)
							VALUES ($1, $2, $3, $4, TRUE)
							ON CONFLICT (organization_id, code) DO NOTHING
						`, catID, orgID, pr.Category, catCode)
						if insertErr == nil {
							categoryID = &catID
						}
					} else {
						categoryID = &catID
					}
				}

				// 2. Resolve or auto-create Brand
				var brandID *uuid.UUID
				if pr.Brand != "" {
					var bID uuid.UUID
					err := tx.QueryRow(ctx, `
						SELECT id FROM brands
						WHERE organization_id = $1 AND (UPPER(code) = UPPER($2) OR UPPER(name) = UPPER($2))
						LIMIT 1
					`, orgID, pr.Brand).Scan(&bID)
					if err != nil {
						bID = uuid.New()
						bCode := strings.ToUpper(strings.ReplaceAll(pr.Brand, " ", "-"))
						if len(bCode) > 50 {
							bCode = bCode[:50]
						}
						_, insertErr := tx.Exec(ctx, `
							INSERT INTO brands (id, organization_id, name, code, is_active)
							VALUES ($1, $2, $3, $4, TRUE)
							ON CONFLICT (organization_id, code) DO NOTHING
						`, bID, orgID, pr.Brand, bCode)
						if insertErr == nil {
							brandID = &bID
						}
					} else {
						brandID = &bID
					}
				}

				// 3. Resolve Base UOM
				var baseUOMID uuid.UUID
				err := tx.QueryRow(ctx, `
					SELECT id FROM uoms WHERE organization_id = $1 AND UPPER(code) = UPPER($2) LIMIT 1
				`, orgID, pr.BaseUOM).Scan(&baseUOMID)
				if err != nil {
					_ = tx.QueryRow(ctx, `
						SELECT id FROM uoms WHERE organization_id = $1 ORDER BY is_base_for_category DESC, created_at ASC LIMIT 1
					`, orgID).Scan(&baseUOMID)
				}

				// 4. Create Product
				prodID := uuid.New()
				_, err = tx.Exec(ctx, `
					INSERT INTO products (id, organization_id, category_id, brand_id, name, description, product_type, base_uom_id, is_active)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE)
				`, prodID, orgID, categoryID, brandID, pr.Name, pr.Description, pr.ProductType, baseUOMID)
				if err != nil {
					return fmt.Errorf("inserting product: %w", err)
				}

				// 5. Create Variant
				varID := uuid.New()
				_, err = tx.Exec(ctx, `
					INSERT INTO product_variants (
						id, organization_id, product_id, sku, variant_name,
						retail_price, wholesale_price, cost_price
					) VALUES ($1, $2, $3, $4, 'Standard', $5, $5, $6)
				`, varID, orgID, prodID, pr.SKU, pr.RetailPrice, pr.CostPrice)
				if err != nil {
					return fmt.Errorf("inserting variant with SKU %q: %w", pr.SKU, err)
				}

				// 6. Insert Barcode
				if pr.Barcode != "" {
					_, _ = tx.Exec(ctx, `
						INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
						VALUES ($1, $2, $3, 'EAN13', TRUE)
						ON CONFLICT (organization_id, barcode) DO NOTHING
					`, orgID, varID, pr.Barcode)
				}

				// 7. Initial Stock
				if pr.ProductType != "service" && pr.InitialStock.IsPositive() {
					var targetWarehouseID uuid.UUID
					if pr.Warehouse != "" {
						_ = tx.QueryRow(ctx, `
							SELECT id FROM warehouses
							WHERE organization_id = $1 AND (UPPER(code) = UPPER($2) OR UPPER(name) = UPPER($2)) AND is_active = TRUE
							LIMIT 1
						`, orgID, pr.Warehouse).Scan(&targetWarehouseID)
					}
					if targetWarehouseID == uuid.Nil {
						_ = tx.QueryRow(ctx, `
							SELECT id FROM warehouses
							WHERE organization_id = $1 AND is_active = TRUE
							ORDER BY created_at ASC LIMIT 1
						`, orgID).Scan(&targetWarehouseID)
					}

					if targetWarehouseID != uuid.Nil {
						var newBalance decimal.Decimal
						err = tx.QueryRow(ctx, `
							INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
							VALUES ($1, $2, $3, $4)
							ON CONFLICT (warehouse_id, variant_id) DO UPDATE
							SET quantity_on_hand = stock_levels.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = NOW()
							RETURNING quantity_on_hand
						`, orgID, targetWarehouseID, varID, pr.InitialStock).Scan(&newBalance)
						if err != nil {
							return fmt.Errorf("initializing stock level: %w", err)
						}

						_, err = tx.Exec(ctx, `
							INSERT INTO stock_ledger_entries (
								organization_id, warehouse_id, variant_id, quantity_change, balance_after,
								unit_cost, reference_type, reference_id
							) VALUES ($1, $2, $3, $4, $5, $6, 'import', $7)
						`, orgID, targetWarehouseID, varID, pr.InitialStock, newBalance, pr.CostPrice, prodID)
						if err != nil {
							return fmt.Errorf("inserting stock ledger entry: %w", err)
						}
					}
				}

				summary.ImportedCount++
				summary.ImportedItems = append(summary.ImportedItems, ImportedProductItem{
					ID:          prodID,
					SKU:         pr.SKU,
					Name:        pr.Name,
					Category:    pr.Category,
					ProductType: pr.ProductType,
					RetailPrice: pr.RetailPrice,
					Stock:       pr.InitialStock,
				})
				return nil
			})

			if err != nil {
				summary.FailedCount++
				summary.Errors = append(summary.Errors, ImportRowError{
					Row:     pr.RowNumber,
					Column:  "SKU/Record",
					Message: err.Error(),
				})
			}
		}

		response.JSON(w, http.StatusOK, summary)
		return
	}

	// In-memory Mock Repository Mode (for local/unit test run)
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	for _, pr := range parsedRows {
		// Check for duplicate SKU in mock products
		skuConflict := false
		for _, p := range h.mockProducts {
			for _, v := range p.Variants {
				if strings.EqualFold(v.SKU, pr.SKU) {
					skuConflict = true
					break
				}
			}
			if skuConflict {
				break
			}
		}

		if skuConflict {
			summary.FailedCount++
			summary.Errors = append(summary.Errors, ImportRowError{
				Row:     pr.RowNumber,
				Column:  "SKU",
				Message: fmt.Sprintf("Duplicate SKU %q already exists", pr.SKU),
			})
			continue
		}

		prodID := uuid.New()
		varID := uuid.New()
		catName := pr.Category
		if catName == "" {
			catName = "General"
		}

		var barcodes []string
		if pr.Barcode != "" {
			barcodes = append(barcodes, pr.Barcode)
		}

		newProduct := &ProductDetail{
			ID:            prodID,
			Name:          pr.Name,
			Description:   pr.Description,
			ProductType:   pr.ProductType,
			CategoryName:  catName,
			BaseUOM:       pr.BaseUOM,
			IsActive:      true,
			TotalStock:    pr.InitialStock,
			OrgTotalStock: pr.InitialStock,
			CreatedAt:     time.Now().UTC(),
			Variants: []VariantDetail{
				{
					ID:             varID,
					SKU:            pr.SKU,
					VariantName:    "Standard",
					RetailPrice:    pr.RetailPrice,
					WholesalePrice: pr.RetailPrice,
					CostPrice:      pr.CostPrice,
					Barcodes:       barcodes,
					StockOnHand:    pr.InitialStock,
				},
			},
		}

		h.mockProducts[prodID.String()] = newProduct

		for _, bc := range barcodes {
			h.mockBarcodes[bc] = &BarcodeLookupResult{
				ProductID:        prodID,
				VariantID:        varID,
				ProductName:      pr.Name,
				VariantName:      "Standard",
				SKU:              pr.SKU,
				ScannedBarcode:   bc,
				BaseUOM:          pr.BaseUOM,
				TransactionUOM:   pr.BaseUOM,
				ConversionFactor: decimal.NewFromInt(1),
				RetailPrice:      pr.RetailPrice,
				WholesalePrice:   pr.RetailPrice,
				CostPrice:        pr.CostPrice,
				AvailableStock:   pr.InitialStock,
			}
		}

		summary.ImportedCount++
		summary.ImportedItems = append(summary.ImportedItems, ImportedProductItem{
			ID:          prodID,
			SKU:         pr.SKU,
			Name:        pr.Name,
			Category:    catName,
			ProductType: pr.ProductType,
			RetailPrice: pr.RetailPrice,
			Stock:       pr.InitialStock,
		})
	}

	response.JSON(w, http.StatusOK, summary)
}
