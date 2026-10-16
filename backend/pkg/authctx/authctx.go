package authctx

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type contextKey string

const identityKey contextKey = "invostar_identity"

var (
	ErrNoIdentityFound       = errors.New("no authentication identity found in context")
	ErrMissingOrganizationID = errors.New("organization ID is missing from identity context")
	ErrMissingUserID         = errors.New("user ID is missing from identity context")
)

// Identity represents the resolved tenant, user, and authorization state for an active request.
type Identity struct {
	OrganizationID uuid.UUID   `json:"organization_id"`
	BranchID       *uuid.UUID  `json:"branch_id,omitempty"`
	WarehouseID    *uuid.UUID  `json:"warehouse_id,omitempty"`
	UserID         uuid.UUID   `json:"user_id"`
	Email          string      `json:"email"`
	IsSuperadmin   bool        `json:"is_superadmin"`
	Roles          []string    `json:"roles"`
	Permissions    []string    `json:"permissions"`
}

// WithIdentity injects an Identity into the provided context.
func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityKey, identity)
}

// FromContext extracts the Identity from the context. Returns false if not present.
func FromContext(ctx context.Context) (Identity, bool) {
	if ctx == nil {
		return Identity{}, false
	}
	id, ok := ctx.Value(identityKey).(Identity)
	return id, ok
}

// RequireOrganizationID returns the organization ID from the context or an error.
func RequireOrganizationID(ctx context.Context) (uuid.UUID, error) {
	id, ok := FromContext(ctx)
	if !ok {
		return uuid.Nil, ErrNoIdentityFound
	}
	if id.OrganizationID == uuid.Nil {
		return uuid.Nil, ErrMissingOrganizationID
	}
	return id.OrganizationID, nil
}

// RequireUserID returns the user ID from the context or an error.
func RequireUserID(ctx context.Context) (uuid.UUID, error) {
	id, ok := FromContext(ctx)
	if !ok {
		return uuid.Nil, ErrNoIdentityFound
	}
	if id.UserID == uuid.Nil {
		return uuid.Nil, ErrMissingUserID
	}
	return id.UserID, nil
}

// HasPermission checks if the identity in context holds the specific permission code or is a Superadmin.
func HasPermission(ctx context.Context, code string) bool {
	id, ok := FromContext(ctx)
	if !ok {
		return false
	}
	if id.IsSuperadmin {
		return true
	}
	for _, p := range id.Permissions {
		if p == code || p == "*:*:*" || p == "*" {
			return true
		}
	}
	return false
}

