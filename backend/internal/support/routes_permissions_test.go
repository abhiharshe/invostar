package support

import (
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Open: []string{},
		Gated: map[string][]string{
			"GET /assignees":               any(rbac.TicketsTicketView),
			"PATCH /tickets/{id}/assign":   any(rbac.TicketsTicketManage),
			"GET /tickets":                 any(rbac.TicketsTicketView),
			"POST /tickets":                any(rbac.TicketsTicketView),
			"GET /tickets/{id}":            any(rbac.TicketsTicketView),
			"PATCH /tickets/{id}/status":   any(rbac.TicketsTicketManage),
			"POST /tickets/{id}/comments":  any(rbac.TicketsTicketView),
			"GET /channels":                any(rbac.ChatMessageView),
			"POST /channels":               any(rbac.ChatChannelCreate),
			"GET /channels/{id}/messages":  any(rbac.ChatMessageView),
			"POST /channels/{id}/messages": any(rbac.ChatMessageSend),
			"POST /channels/{id}/read":     any(rbac.ChatMessageView),
			"GET /ws":                      any(rbac.ChatMessageView),
		},
	}.Check(t, NewHandler(nil).Routes())
}
