package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ListProductGroups returns all product groups / combos / BOMs for the active organization.
func (h *Handler) ListProductGroups(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	groupType := strings.TrimSpace(r.URL.Query().Get("group_type"))
	isActiveStr := strings.TrimSpace(r.URL.Query().Get("is_active"))

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		query := `
			SELECT
				pg.id, pg.organization_id, pg.product_id,
				p.name AS product_name,
				COALESCE(pv.sku, '') AS product_sku,
				pg.name, COALESCE(pg.description, ''),
				pg.group_type, pg.pricing_type,
				pg.discount_percentage, pg.auto_explode_in_pos,
				pg.is_active, pg.created_at, pg.updated_at,
				COUNT(pgi.id) AS total_components,
				COALESCE(SUM(pgi.quantity * pv_comp.cost_price), 0) AS calculated_cost,
				COALESCE(SUM(pgi.quantity * pv_comp.retail_price), 0) AS calculated_price,
				COALESCE(MIN(FLOOR(COALESCE(sl.quantity_on_hand, 0) / NULLIF(pgi.quantity, 0))), 0) AS max_assemblable_qty
			FROM product_groups pg
			JOIN products p ON p.id = pg.product_id
			LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.is_active = TRUE
			LEFT JOIN product_group_items pgi ON pgi.product_group_id = pg.id
			LEFT JOIN product_variants pv_comp ON pv_comp.id = pgi.component_variant_id
			LEFT JOIN stock_levels sl ON sl.variant_id = pgi.component_variant_id
			WHERE pg.organization_id = $1
		`
		args := []any{orgID}
		argIdx := 2

		if search != "" {
			query += fmt.Sprintf(" AND (pg.name ILIKE $%d OR p.name ILIKE $%d OR pv.sku ILIKE $%d)", argIdx, argIdx, argIdx)
			args = append(args, "%"+search+"%")
			argIdx++
		}
		if groupType != "" {
			query += fmt.Sprintf(" AND pg.group_type = $%d", argIdx)
			args = append(args, groupType)
			argIdx++
		}
		if isActiveStr != "" {
			isActive := strings.EqualFold(isActiveStr, "true")
			query += fmt.Sprintf(" AND pg.is_active = $%d", argIdx)
			args = append(args, isActive)
			argIdx++
		}

		query += `
			GROUP BY pg.id, pg.organization_id, pg.product_id, p.name, pv.sku,
			         pg.name, pg.description, pg.group_type, pg.pricing_type,
			         pg.discount_percentage, pg.auto_explode_in_pos, pg.is_active,
			         pg.created_at, pg.updated_at
			ORDER BY pg.name ASC
		`

		rows, err := h.db.Query(ctx, query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Querying product groups: %v", err))
			return
		}
		defer rows.Close()

		groups := make([]ProductGroup, 0)
		for rows.Next() {
			var g ProductGroup
			err := rows.Scan(
				&g.ID, &g.OrganizationID, &g.ProductID,
				&g.ProductName, &g.ProductSKU,
				&g.Name, &g.Description,
				&g.GroupType, &g.PricingType,
				&g.DiscountPercentage, &g.AutoExplodeInPOS,
				&g.IsActive, &g.CreatedAt, &g.UpdatedAt,
				&g.TotalComponents,
				&g.CalculatedCost,
				&g.CalculatedPrice,
				&g.MaxAssemblableQty,
			)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", fmt.Sprintf("Scanning product group: %v", err))
				return
			}
			groups = append(groups, g)
		}

		response.JSON(w, http.StatusOK, groups)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	result := make([]ProductGroup, 0)
	for _, pg := range h.mockGroups {
		if search != "" && !strings.Contains(strings.ToLower(pg.Name), strings.ToLower(search)) &&
			!strings.Contains(strings.ToLower(pg.ProductSKU), strings.ToLower(search)) {
			continue
		}
		if groupType != "" && !strings.EqualFold(pg.GroupType, groupType) {
			continue
		}
		if isActiveStr != "" && pg.IsActive != strings.EqualFold(isActiveStr, "true") {
			continue
		}
		result = append(result, pg.ProductGroup)
	}

	response.JSON(w, http.StatusOK, result)
}

// GetProductGroup returns full details of a specific product group including its component items.
func (h *Handler) GetProductGroup(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	groupID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product group ID")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		var detail ProductGroupDetail
		err = h.db.QueryRow(ctx, `
			SELECT
				pg.id, pg.organization_id, pg.product_id,
				p.name AS product_name,
				COALESCE(pv.sku, '') AS product_sku,
				pg.name, COALESCE(pg.description, ''),
				pg.group_type, pg.pricing_type,
				pg.discount_percentage, pg.auto_explode_in_pos,
				pg.is_active, pg.created_at, pg.updated_at
			FROM product_groups pg
			JOIN products p ON p.id = pg.product_id
			LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.is_active = TRUE
			WHERE pg.id = $1 AND pg.organization_id = $2
		`, groupID, orgID).Scan(
			&detail.ID, &detail.OrganizationID, &detail.ProductID,
			&detail.ProductName, &detail.ProductSKU,
			&detail.Name, &detail.Description,
			&detail.GroupType, &detail.PricingType,
			&detail.DiscountPercentage, &detail.AutoExplodeInPOS,
			&detail.IsActive, &detail.CreatedAt, &detail.UpdatedAt,
		)
		if err != nil {
			if err == pgx.ErrNoRows {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Querying product group: %v", err))
			return
		}

		// Query Items
		itemRows, err := h.db.Query(ctx, `
			SELECT
				pgi.id, pgi.organization_id, pgi.product_group_id,
				pgi.component_product_id, cp.name AS component_product_name,
				pgi.component_variant_id, cv.variant_name AS component_variant_name,
				cv.sku AS component_sku,
				pgi.quantity, pgi.uom_id, COALESCE(u.code, '') AS uom_code,
				pgi.unit_cost_share_pct, pgi.is_optional, pgi.sort_order,
				cv.cost_price, cv.retail_price,
				COALESCE(sl.quantity_on_hand, 0) AS component_stock_on_hand,
				pgi.created_at, pgi.updated_at
			FROM product_group_items pgi
			JOIN products cp ON cp.id = pgi.component_product_id
			JOIN product_variants cv ON cv.id = pgi.component_variant_id
			LEFT JOIN uoms u ON u.id = pgi.uom_id
			LEFT JOIN stock_levels sl ON sl.variant_id = pgi.component_variant_id
			WHERE pgi.product_group_id = $1 AND pgi.organization_id = $2
			ORDER BY pgi.sort_order ASC, pgi.created_at ASC
		`, groupID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Querying group items: %v", err))
			return
		}
		defer itemRows.Close()

		items := make([]ProductGroupItem, 0)
		calcCost := decimal.Zero
		calcPrice := decimal.Zero
		var minAssemblable *decimal.Decimal

		for itemRows.Next() {
			var it ProductGroupItem
			err := itemRows.Scan(
				&it.ID, &it.OrganizationID, &it.ProductGroupID,
				&it.ComponentProductID, &it.ComponentProductName,
				&it.ComponentVariantID, &it.ComponentVariantName,
				&it.ComponentSKU,
				&it.Quantity, &it.UOMID, &it.UOMCode,
				&it.UnitCostSharePct, &it.IsOptional, &it.SortOrder,
				&it.ComponentCostPrice, &it.ComponentRetailPrice,
				&it.ComponentStockOnHand,
				&it.CreatedAt, &it.UpdatedAt,
			)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", fmt.Sprintf("Scanning group item: %v", err))
				return
			}
			items = append(items, it)

			calcCost = calcCost.Add(it.Quantity.Mul(it.ComponentCostPrice))
			calcPrice = calcPrice.Add(it.Quantity.Mul(it.ComponentRetailPrice))

			if !it.Quantity.IsZero() {
				avail := it.ComponentStockOnHand.Div(it.Quantity).Floor()
				if minAssemblable == nil || avail.LessThan(*minAssemblable) {
					minAssemblable = &avail
				}
			}
		}

		detail.Items = items
		detail.TotalComponents = len(items)
		detail.CalculatedCost = calcCost
		detail.CalculatedPrice = calcPrice
		if minAssemblable != nil {
			detail.MaxAssemblableQty = *minAssemblable
		}

		response.JSON(w, http.StatusOK, detail)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	group, found := h.mockGroups[groupID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
		return
	}

	response.JSON(w, http.StatusOK, group)
}

// CreateProductGroup creates a new product group/combo/assembly and optional composite product.
func (h *Handler) CreateProductGroup(w http.ResponseWriter, r *http.Request) {
	var req CreateProductGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product group name is required")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "A product group must contain at least one component item")
		return
	}

	groupType := strings.ToLower(strings.TrimSpace(req.GroupType))
	if groupType == "" {
		groupType = "combo"
	}
	if groupType != "combo" && groupType != "bundle" && groupType != "assembly" {
		groupType = "combo"
	}

	pricingType := strings.ToLower(strings.TrimSpace(req.PricingType))
	if pricingType == "" {
		pricingType = "fixed"
	}
	if pricingType != "fixed" && pricingType != "sum" {
		pricingType = "fixed"
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	groupID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		var productID uuid.UUID
		var variantID uuid.UUID

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Resolve or create parent composite product
			if req.ProductID != nil && *req.ProductID != uuid.Nil {
				productID = *req.ProductID
				// Ensure product_type is composite
				_, err := tx.Exec(ctx, `
					UPDATE products
					SET product_type = 'composite', updated_at = NOW()
					WHERE id = $1 AND organization_id = $2
				`, productID, orgID)
				if err != nil {
					return fmt.Errorf("updating product type to composite: %w", err)
				}
			} else {
				// Auto-create parent product
				productID = uuid.New()
				variantID = uuid.New()

				sku := strings.TrimSpace(req.SKU)
				if sku == "" {
					sku = fmt.Sprintf("GRP-%s-%d", strings.ToUpper(groupType[:3]), time.Now().UnixNano()%100000)
				}

				var baseUOMID uuid.UUID
				_ = tx.QueryRow(ctx, `
					SELECT id FROM uoms WHERE organization_id = $1 ORDER BY is_base_for_category DESC LIMIT 1
				`, orgID).Scan(&baseUOMID)

				_, err := tx.Exec(ctx, `
					INSERT INTO products (
						id, organization_id, category_id, name, description,
						product_type, base_uom_id, is_active
					) VALUES ($1, $2, $3, $4, $5, 'composite', $6, TRUE)
				`, productID, orgID, req.CategoryID, req.Name, req.Description, baseUOMID)
				if err != nil {
					return fmt.Errorf("creating composite product: %w", err)
				}

				retailPrice := decimal.Zero
				if req.FixedRetailPrice != nil {
					retailPrice = *req.FixedRetailPrice
				}

				_, err = tx.Exec(ctx, `
					INSERT INTO product_variants (
						id, organization_id, product_id, sku, variant_name,
						retail_price, wholesale_price, cost_price
					) VALUES ($1, $2, $3, $4, 'Standard Bundle', $5, $5, 0.0000)
				`, variantID, orgID, productID, sku, retailPrice)
				if err != nil {
					return fmt.Errorf("creating composite variant: %w", err)
				}
			}

			// Insert product_groups header
			_, err := tx.Exec(ctx, `
				INSERT INTO product_groups (
					id, organization_id, product_id, name, description,
					group_type, pricing_type, discount_percentage,
					auto_explode_in_pos, is_active
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			`, groupID, orgID, productID, req.Name, req.Description,
				groupType, pricingType, req.DiscountPercentage,
				req.AutoExplodeInPOS, isActive)
			if err != nil {
				return fmt.Errorf("inserting product group header: %w", err)
			}

			// Insert product_group_items
			for idx, item := range req.Items {
				if item.ComponentProductID == uuid.Nil || item.ComponentVariantID == uuid.Nil {
					continue
				}
				qty := item.Quantity
				if !qty.IsPositive() {
					qty = decimal.NewFromInt(1)
				}

				_, err := tx.Exec(ctx, `
					INSERT INTO product_group_items (
						id, organization_id, product_group_id,
						component_product_id, component_variant_id,
						quantity, uom_id, unit_cost_share_pct,
						is_optional, sort_order
					) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9)
				`, orgID, groupID, item.ComponentProductID, item.ComponentVariantID,
					qty, item.UOMID, item.UnitCostSharePct, item.IsOptional, idx)
				if err != nil {
					return fmt.Errorf("inserting component item %d: %w", idx, err)
				}
			}

			return nil
		})

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "CREATE_GROUP_FAILED", err.Error())
			return
		}

		// Load and return created group
		h.loadAndReturnGroup(w, r, orgID, groupID, http.StatusCreated)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	var productID uuid.UUID
	var sku string
	if req.ProductID != nil && *req.ProductID != uuid.Nil {
		productID = *req.ProductID
		if p, ok := h.mockProducts[productID.String()]; ok {
			p.ProductType = "composite"
			if len(p.Variants) > 0 {
				sku = p.Variants[0].SKU
			}
		}
	} else {
		productID = uuid.New()
		sku = req.SKU
		if sku == "" {
			sku = fmt.Sprintf("GRP-%s-%d", strings.ToUpper(groupType[:3]), time.Now().UnixNano()%100000)
		}
		retailPrice := decimal.Zero
		if req.FixedRetailPrice != nil {
			retailPrice = *req.FixedRetailPrice
		}
		newProd := &ProductDetail{
			ID:            productID,
			Name:          req.Name,
			Description:   req.Description,
			ProductType:   "composite",
			CategoryName:  "Combos & Bundles",
			BaseUOM:       "PCS",
			IsActive:      isActive,
			TotalStock:    decimal.Zero,
			OrgTotalStock: decimal.Zero,
			CreatedAt:     time.Now().UTC(),
			Variants: []VariantDetail{
				{
					ID:             uuid.New(),
					SKU:            sku,
					VariantName:    "Standard Bundle",
					RetailPrice:    retailPrice,
					WholesalePrice: retailPrice,
					CostPrice:      decimal.Zero,
				},
			},
		}
		h.mockProducts[productID.String()] = newProd
	}

	mockItems := make([]ProductGroupItem, 0)
	calcCost := decimal.Zero
	calcPrice := decimal.Zero
	for idx, item := range req.Items {
		compName := "Component Item"
		compCost := decimal.NewFromFloat(5.00)
		compRetail := decimal.NewFromFloat(10.00)
		if cp, ok := h.mockProducts[item.ComponentProductID.String()]; ok {
			compName = cp.Name
			if len(cp.Variants) > 0 {
				compCost = cp.Variants[0].CostPrice
				compRetail = cp.Variants[0].RetailPrice
			}
		}

		it := ProductGroupItem{
			ID:                   uuid.New(),
			OrganizationID:       uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			ProductGroupID:       groupID,
			ComponentProductID:   item.ComponentProductID,
			ComponentProductName: compName,
			ComponentVariantID:   item.ComponentVariantID,
			ComponentVariantName: "Standard",
			ComponentSKU:         "SKU-COMP",
			Quantity:             item.Quantity,
			UnitCostSharePct:     item.UnitCostSharePct,
			IsOptional:           item.IsOptional,
			SortOrder:            idx,
			ComponentCostPrice:   compCost,
			ComponentRetailPrice: compRetail,
			ComponentStockOnHand: decimal.NewFromInt(50),
			CreatedAt:            time.Now().UTC(),
			UpdatedAt:            time.Now().UTC(),
		}
		mockItems = append(mockItems, it)
		calcCost = calcCost.Add(it.Quantity.Mul(compCost))
		calcPrice = calcPrice.Add(it.Quantity.Mul(compRetail))
	}

	created := &ProductGroupDetail{
		ProductGroup: ProductGroup{
			ID:                 groupID,
			OrganizationID:     uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			ProductID:          productID,
			ProductName:        req.Name,
			ProductSKU:         sku,
			Name:               req.Name,
			Description:        req.Description,
			GroupType:          groupType,
			PricingType:        pricingType,
			DiscountPercentage: req.DiscountPercentage,
			AutoExplodeInPOS:   req.AutoExplodeInPOS,
			IsActive:           isActive,
			TotalComponents:    len(mockItems),
			CalculatedCost:     calcCost,
			CalculatedPrice:    calcPrice,
			MaxAssemblableQty:  decimal.NewFromInt(25),
			CreatedAt:          time.Now().UTC(),
			UpdatedAt:          time.Now().UTC(),
		},
		Items: mockItems,
	}

	h.mockGroups[groupID.String()] = created
	response.JSON(w, http.StatusCreated, created)
}

// UpdateProductGroup updates an existing product group and synchronizes component items.
func (h *Handler) UpdateProductGroup(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	groupID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product group ID")
		return
	}

	var req UpdateProductGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product group name is required")
		return
	}

	groupType := strings.ToLower(strings.TrimSpace(req.GroupType))
	if groupType == "" {
		groupType = "combo"
	}
	pricingType := strings.ToLower(strings.TrimSpace(req.PricingType))
	if pricingType == "" {
		pricingType = "fixed"
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Update header
			cmd, err := tx.Exec(ctx, `
				UPDATE product_groups
				SET name = $1, description = $2, group_type = $3,
				    pricing_type = $4, discount_percentage = $5,
				    auto_explode_in_pos = $6,
				    is_active = COALESCE($7, is_active),
				    updated_at = NOW()
				WHERE id = $8 AND organization_id = $9
			`, req.Name, req.Description, groupType, pricingType,
				req.DiscountPercentage, req.AutoExplodeInPOS, req.IsActive,
				groupID, orgID)
			if err != nil {
				return fmt.Errorf("updating product group header: %w", err)
			}
			if cmd.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}

			// If components provided, replace them
			if len(req.Items) > 0 {
				_, err = tx.Exec(ctx, `
					DELETE FROM product_group_items
					WHERE product_group_id = $1 AND organization_id = $2
				`, groupID, orgID)
				if err != nil {
					return fmt.Errorf("clearing existing items: %w", err)
				}

				for idx, item := range req.Items {
					if item.ComponentProductID == uuid.Nil || item.ComponentVariantID == uuid.Nil {
						continue
					}
					qty := item.Quantity
					if !qty.IsPositive() {
						qty = decimal.NewFromInt(1)
					}
					_, err = tx.Exec(ctx, `
						INSERT INTO product_group_items (
							id, organization_id, product_group_id,
							component_product_id, component_variant_id,
							quantity, uom_id, unit_cost_share_pct,
							is_optional, sort_order
						) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9)
					`, orgID, groupID, item.ComponentProductID, item.ComponentVariantID,
						qty, item.UOMID, item.UnitCostSharePct, item.IsOptional, idx)
					if err != nil {
						return fmt.Errorf("inserting item %d: %w", idx, err)
					}
				}
			}

			return nil
		})

		if err != nil {
			if err == pgx.ErrNoRows {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "UPDATE_GROUP_FAILED", err.Error())
			return
		}

		h.loadAndReturnGroup(w, r, orgID, groupID, http.StatusOK)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	group, found := h.mockGroups[groupID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
		return
	}

	group.Name = req.Name
	group.Description = req.Description
	group.GroupType = groupType
	group.PricingType = pricingType
	group.DiscountPercentage = req.DiscountPercentage
	group.AutoExplodeInPOS = req.AutoExplodeInPOS
	if req.IsActive != nil {
		group.IsActive = *req.IsActive
	}
	group.UpdatedAt = time.Now().UTC()

	response.JSON(w, http.StatusOK, group)
}

// DeleteProductGroup deletes a product group.
func (h *Handler) DeleteProductGroup(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	groupID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product group ID")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		cmd, err := h.db.Exec(ctx, `
			DELETE FROM product_groups
			WHERE id = $1 AND organization_id = $2
		`, groupID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DELETE_GROUP_FAILED", err.Error())
			return
		}
		if cmd.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
			return
		}

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Product group deleted successfully",
		})
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	if _, found := h.mockGroups[groupID.String()]; !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product group not found")
		return
	}

	delete(h.mockGroups, groupID.String())
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Product group deleted successfully",
	})
}

// Helper to load and return a ProductGroupDetail response
func (h *Handler) loadAndReturnGroup(w http.ResponseWriter, r *http.Request, orgID, groupID uuid.UUID, statusCode int) {
	ctx := r.Context()
	var detail ProductGroupDetail
	err := h.db.QueryRow(ctx, `
		SELECT
			pg.id, pg.organization_id, pg.product_id,
			p.name AS product_name,
			COALESCE(pv.sku, '') AS product_sku,
			pg.name, COALESCE(pg.description, ''),
			pg.group_type, pg.pricing_type,
			pg.discount_percentage, pg.auto_explode_in_pos,
			pg.is_active, pg.created_at, pg.updated_at
		FROM product_groups pg
		JOIN products p ON p.id = pg.product_id
		LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.is_active = TRUE
		WHERE pg.id = $1 AND pg.organization_id = $2
	`, groupID, orgID).Scan(
		&detail.ID, &detail.OrganizationID, &detail.ProductID,
		&detail.ProductName, &detail.ProductSKU,
		&detail.Name, &detail.Description,
		&detail.GroupType, &detail.PricingType,
		&detail.DiscountPercentage, &detail.AutoExplodeInPOS,
		&detail.IsActive, &detail.CreatedAt, &detail.UpdatedAt,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "RELOAD_ERROR", fmt.Sprintf("Failed to reload group: %v", err))
		return
	}

	// Load items
	rows, err := h.db.Query(ctx, `
		SELECT
			pgi.id, pgi.organization_id, pgi.product_group_id,
			pgi.component_product_id, cp.name AS component_product_name,
			pgi.component_variant_id, cv.variant_name AS component_variant_name,
			cv.sku AS component_sku,
			pgi.quantity, pgi.uom_id, COALESCE(u.code, '') AS uom_code,
			pgi.unit_cost_share_pct, pgi.is_optional, pgi.sort_order,
			cv.cost_price, cv.retail_price,
			COALESCE(sl.quantity_on_hand, 0) AS component_stock_on_hand,
			pgi.created_at, pgi.updated_at
		FROM product_group_items pgi
		JOIN products cp ON cp.id = pgi.component_product_id
		JOIN product_variants cv ON cv.id = pgi.component_variant_id
		LEFT JOIN uoms u ON u.id = pgi.uom_id
		LEFT JOIN stock_levels sl ON sl.variant_id = pgi.component_variant_id
		WHERE pgi.product_group_id = $1 AND pgi.organization_id = $2
		ORDER BY pgi.sort_order ASC, pgi.created_at ASC
	`, groupID, orgID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var it ProductGroupItem
			if err := rows.Scan(
				&it.ID, &it.OrganizationID, &it.ProductGroupID,
				&it.ComponentProductID, &it.ComponentProductName,
				&it.ComponentVariantID, &it.ComponentVariantName,
				&it.ComponentSKU,
				&it.Quantity, &it.UOMID, &it.UOMCode,
				&it.UnitCostSharePct, &it.IsOptional, &it.SortOrder,
				&it.ComponentCostPrice, &it.ComponentRetailPrice,
				&it.ComponentStockOnHand,
				&it.CreatedAt, &it.UpdatedAt,
			); err == nil {
				detail.Items = append(detail.Items, it)
			}
		}
	}

	detail.TotalComponents = len(detail.Items)
	response.JSON(w, statusCode, detail)
}
