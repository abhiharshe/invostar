package procurement

import (
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
)

// mockAuth authenticates mock-mode (no database) handler tests as the demo organization whose
// seed data the mock handlers serve.
var mockAuth = authctx.StaticIdentityMiddleware(authctx.Identity{IsSuperadmin: true,
	OrganizationID: uuid.MustParse("00000000-0000-0000-0000-000000000001"),
	UserID:         uuid.MustParse("00000000-0000-0000-0000-0000000000a1"),
})
