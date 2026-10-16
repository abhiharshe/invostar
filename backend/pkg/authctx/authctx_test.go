package authctx_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestIdentityContext(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	branchID := uuid.New()

	id := authctx.Identity{
		OrganizationID: orgID,
		BranchID:       &branchID,
		UserID:         userID,
		Email:          "cashier@invostar.local",
		IsSuperadmin:   false,
		Roles:          []string{"Cashier"},
		Permissions:    []string{"pos:cart:view", "pos:cart:discount"},
	}

	ctx := authctx.WithIdentity(context.Background(), id)

	extracted, ok := authctx.FromContext(ctx)
	if !ok {
		t.Fatalf("expected identity to be found in context")
	}
	if extracted.OrganizationID != orgID {
		t.Errorf("expected orgID %s, got %s", orgID, extracted.OrganizationID)
	}
	if extracted.UserID != userID {
		t.Errorf("expected userID %s, got %s", userID, extracted.UserID)
	}

	gotOrgID, err := authctx.RequireOrganizationID(ctx)
	if err != nil || gotOrgID != orgID {
		t.Errorf("RequireOrganizationID failed: %v", err)
	}

	gotUserID, err := authctx.RequireUserID(ctx)
	if err != nil || gotUserID != userID {
		t.Errorf("RequireUserID failed: %v", err)
	}

	// Permissions check
	if !authctx.HasPermission(ctx, "pos:cart:view") {
		t.Errorf("expected permission 'pos:cart:view' to be true")
	}
	if !authctx.HasPermission(ctx, "pos:cart:discount") {
		t.Errorf("expected permission 'pos:cart:discount' to be true")
	}
	if authctx.HasPermission(ctx, "accounting:journal:post") {
		t.Errorf("expected permission 'accounting:journal:post' to be false")
	}
}

func TestSuperadminBypass(t *testing.T) {
	adminID := authctx.Identity{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		IsSuperadmin:   true,
		Permissions:    nil, // Has no explicit permissions listed
	}

	ctx := authctx.WithIdentity(context.Background(), adminID)

	if !authctx.HasPermission(ctx, "any:arbitrary:permission") {
		t.Errorf("expected superadmin to have all permissions implicitly")
	}
}

func TestMissingIdentity(t *testing.T) {
	ctx := context.Background()

	_, ok := authctx.FromContext(ctx)
	if ok {
		t.Errorf("expected FromContext to return false on empty context")
	}

	_, err := authctx.RequireOrganizationID(ctx)
	if err == nil {
		t.Errorf("expected error on missing organization id")
	}

	_, err = authctx.RequireUserID(ctx)
	if err == nil {
		t.Errorf("expected error on missing user id")
	}
}

