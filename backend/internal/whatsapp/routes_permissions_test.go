package whatsapp

import (
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Public: []string{"GET /webhook", "POST /webhook"},
		Gated: map[string][]string{
			"GET /templates": any(rbac.WhatsappMessageSend, rbac.WhatsappTemplateManage),
			"GET /messages":  any(rbac.WhatsappMessageSend),
			"POST /send":     any(rbac.WhatsappMessageSend),
		},
	}.Check(t, NewHandler(nil).Routes())
}
