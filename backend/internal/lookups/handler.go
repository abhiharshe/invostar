// Package lookups is the one source for dropdowns: a small searchable, paginated list per kind of
// record, plus label resolution for values a form already holds.
package lookups

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPerPage = 20
	maxPerPage     = 50
	maxKeys        = 100 // ids= / codes= / exclude=
	maxWords       = 6
)

// Option is one dropdown entry. Data carries the extra fields a form copies from the record.
type Option struct {
	ID       uuid.UUID       `json:"id"`
	Label    string          `json:"label"`
	Sublabel string          `json:"sublabel,omitempty"`
	Code     string          `json:"code,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
}

type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
}

func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	h := &Handler{db: db}
	if len(authMiddleware) > 0 {
		h.authMiddleware = authMiddleware[0]
	}
	return h
}

// Routes serves GET /{resource}?q=&page=&per_page=&exclude=<ids>&<resource filters>, and
// GET /{resource}?ids=<ids> or ?codes=<codes> to resolve values already chosen.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)
	for _, res := range resources {
		if len(res.permissions) == 0 {
			r.Get("/"+res.name, h.list(res))
			continue
		}
		r.With(rbac.RequireAnyPermission(res.permissions...)).Get("/"+res.name, h.list(res))
	}
	return r
}

func (h *Handler) list(res resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orgID, err := authctx.RequireOrganizationID(r.Context())
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
			return
		}
		q, err := buildQuery(res, orgID, r.URL.Query())
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_FILTER", err.Error())
			return
		}
		if h.db == nil {
			response.Error(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database is not available")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		options, total, err := h.run(ctx, q)
		if err != nil {
			slog.Error("lookup query", "error", err, "resource", res.name, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not load the options")
			return
		}
		response.JSONWithMeta(w, http.StatusOK, options, &response.Meta{
			Page: q.page, PerPage: q.perPage, Total: total,
			TotalPages: int((total + int64(q.perPage) - 1) / int64(q.perPage)),
		})
	}
}

func (h *Handler) run(ctx context.Context, q query) ([]Option, int64, error) {
	var total int64
	if err := h.db.QueryRow(ctx, q.countSQL, q.args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count: %w", err)
	}
	rows, err := h.db.Query(ctx, q.listSQL, q.args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list: %w", err)
	}
	defer rows.Close()
	options := []Option{}
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.Label, &o.Sublabel, &o.Code, &o.Data); err != nil {
			return nil, 0, fmt.Errorf("scan: %w", err)
		}
		options = append(options, o)
	}
	return options, total, rows.Err()
}

type query struct {
	countSQL, listSQL string
	args              []any
	page, perPage     int
}

// buildQuery turns request parameters into SQL. Client values are only ever bound as arguments.
func buildQuery(res resource, orgID uuid.UUID, params url.Values) (query, error) {
	where := []string{"t.organization_id = $1"}
	args := []any{orgID}
	bind := func(cond string, value any) {
		args = append(args, value)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}

	q := query{page: positive(params.Get("page"), 1), perPage: min(positive(params.Get("per_page"), defaultPerPage), maxPerPage)}

	// Resolving a stored value ignores every other filter: an archived record must keep its label.
	if params.Has("ids") || params.Has("codes") {
		q.page, q.perPage = 1, maxKeys
		if params.Has("ids") {
			ids, err := parseIDs("ids", params.Get("ids"))
			if err != nil {
				return q, err
			}
			bind("t.id = ANY(?)", ids)
		} else {
			if res.code == "" {
				return q, fmt.Errorf("%s cannot be looked up by code", res.name)
			}
			codes, err := splitKeys("codes", params.Get("codes"))
			if err != nil {
				return q, err
			}
			bind(res.code+" = ANY(?)", codes)
		}
	} else {
		if res.selectable != "" {
			where = append(where, "("+res.selectable+")")
		}
		words := strings.Fields(params.Get("q"))
		for _, word := range words[:min(len(words), maxWords)] {
			matches := make([]string, len(res.search))
			for i, expr := range res.search {
				matches[i] = expr + " ILIKE ?"
			}
			bind("("+strings.Join(matches, " OR ")+")", "%"+escapeLike(word)+"%")
		}
		if raw := params.Get("exclude"); raw != "" {
			ids, err := parseIDs("exclude", raw)
			if err != nil {
				return q, err
			}
			bind("t.id <> ALL(?)", ids)
		}
		for name, f := range res.filters {
			raw := strings.TrimSpace(params.Get(name))
			if raw == "" {
				continue
			}
			switch f.kind {
			case uuidFilter:
				id, err := uuid.Parse(raw)
				if err != nil {
					return q, fmt.Errorf("%s must be an id", name)
				}
				bind(f.cond, id)
			case listFilter:
				values, err := splitKeys(name, raw)
				if err != nil {
					return q, err
				}
				bind(f.cond, values)
			case flagFilter:
				if raw == "true" {
					where = append(where, f.cond)
				}
			}
		}
	}

	from := " FROM " + res.from + " WHERE " + strings.Join(where, " AND ")
	q.countSQL = "SELECT COUNT(*)" + from
	q.listSQL = fmt.Sprintf("SELECT t.id, %s, %s, %s, %s%s ORDER BY %s LIMIT %d OFFSET %d",
		res.label, orDefault(res.sublabel, "''"), orDefault(res.code, "''"), orDefault(res.data, "NULL::jsonb"),
		from, res.order, q.perPage, (q.page-1)*q.perPage)
	q.args = args
	return q, nil
}

func positive(raw string, fallback int) int {
	// The upper bound keeps the OFFSET arithmetic far away from overflow.
	if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 1_000_000 {
		return n
	}
	return fallback
}

func splitKeys(name, raw string) ([]string, error) {
	keys := []string{}
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			keys = append(keys, part)
		}
	}
	if len(keys) > maxKeys {
		return nil, fmt.Errorf("%s accepts at most %d values", name, maxKeys)
	}
	return keys, nil
}

func parseIDs(name, raw string) ([]uuid.UUID, error) {
	keys, err := splitKeys(name, raw)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(keys))
	for i, key := range keys {
		if ids[i], err = uuid.Parse(key); err != nil {
			return nil, fmt.Errorf("%s must be a list of ids", name)
		}
	}
	return ids, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(s string) string { return likeEscaper.Replace(s) }

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
