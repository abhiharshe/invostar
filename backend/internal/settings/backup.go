package settings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
)

// A database backup holds every row of every organization, including password hashes. It is
// therefore limited to a superadmin, and refused when the database holds more than one
// organization.

const backupTimeout = 10 * time.Minute

type backupStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// requireSuperadmin checks the token and then the user row, so a revoked or deactivated
// superadmin cannot use a token issued earlier.
func (h *Handler) requireSuperadmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := authctx.FromContext(r.Context())
		if !ok || !id.IsSuperadmin {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only a superadmin can back up the database")
			return
		}
		var current bool
		err := h.db.QueryRow(r.Context(), `
			SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND organization_id = $2 AND is_superadmin AND is_active)`,
			id.UserID, id.OrganizationID).Scan(&current)
		if err != nil {
			slog.Error("settings: checking superadmin failed", slog.String("error", err.Error()))
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not check your access")
			return
		}
		if !current {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only a superadmin can back up the database")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// backupBlocked returns why a backup cannot be taken, or "" when it can.
func (h *Handler) backupBlocked(ctx context.Context) (string, error) {
	var orgs int
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM organizations`).Scan(&orgs); err != nil {
		return "", fmt.Errorf("counting organizations: %w", err)
	}
	if orgs != 1 {
		return "This database holds more than one organization, so a full backup is not available here. Ask the server administrator.", nil
	}
	if _, err := exec.LookPath("pg_dump"); err != nil {
		return "The server does not have the pg_dump tool installed.", nil
	}
	return "", nil
}

// GetBackupStatus tells the settings page whether a backup can be downloaded.
func (h *Handler) GetBackupStatus(w http.ResponseWriter, r *http.Request) {
	reason, err := h.backupBlocked(r.Context())
	if err != nil {
		slog.Error("settings: backup status failed", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not check whether a backup is possible")
		return
	}
	response.JSON(w, http.StatusOK, backupStatus{Available: reason == "", Reason: reason})
}

// DownloadBackup dumps the database in pg_restore's custom format and sends it as a file. The dump
// is written to a temporary file first, so a failure is an error response, never a partial backup.
func (h *Handler) DownloadBackup(w http.ResponseWriter, r *http.Request) {
	id, _ := authctx.FromContext(r.Context())
	reason, err := h.backupBlocked(r.Context())
	if err != nil {
		slog.Error("settings: backup check failed", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not start the backup")
		return
	}
	if reason != "" {
		response.Error(w, http.StatusConflict, "BACKUP_UNAVAILABLE", reason)
		return
	}
	if !h.backupLock.TryLock() {
		response.Error(w, http.StatusConflict, "BACKUP_IN_PROGRESS", "A backup is already being taken")
		return
	}
	defer h.backupLock.Unlock()

	fail := func(what string, err error) {
		slog.Error("settings: database backup failed", slog.String("step", what), slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "BACKUP_FAILED", "The backup could not be created; see the server log")
	}

	// A dump can outlast the gateway's request and write deadlines.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), backupTimeout)
	defer cancel()
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(backupTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		fail("extending the write deadline", err)
		return
	}

	file, err := os.CreateTemp("", "invostar-backup-*.dump")
	if err != nil {
		fail("creating a temporary file", err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if err := h.dumpDatabase(ctx, file.Name()); err != nil {
		fail("pg_dump", err)
		return
	}
	info, err := file.Stat()
	if err != nil {
		fail("reading the dump", err)
		return
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	// No record, no download.
	if _, err := h.db.Exec(ctx, `
		INSERT INTO audit_logs (organization_id, actor_user_id, action, resource_type, resource_id, metadata, ip_address)
		VALUES ($1, $2, 'database.backup', 'database', $1, jsonb_build_object('size_bytes', $3::bigint), $4)`,
		id.OrganizationID, id.UserID, info.Size(), ip); err != nil {
		fail("writing the audit log", err)
		return
	}

	name := "invostar-backup-" + time.Now().UTC().Format("20060102-150405") + ".dump"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, file); err != nil {
		slog.Warn("settings: sending the backup was interrupted", slog.String("error", err.Error()))
	}
}

// dumpDatabase runs pg_dump against the pool's database. The password goes in the environment,
// not the command line, where other users of the machine could read it.
func (h *Handler) dumpDatabase(ctx context.Context, path string) error {
	conn := h.db.Config().ConnConfig
	target, err := url.Parse(h.db.Config().ConnString())
	if err != nil || !strings.HasPrefix(target.Scheme, "postgres") {
		return errors.New("the database connection is not a postgres:// URL")
	}
	if target.User != nil {
		target.User = url.User(target.User.Username())
	}
	query := target.Query()
	for key := range query {
		if key == "password" || strings.HasPrefix(key, "pool_") {
			query.Del(key)
		}
	}
	target.RawQuery = query.Encode()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--no-password", "--file="+path, "--dbname="+target.String())
	cmd.Env = append(os.Environ(), "PGPASSWORD="+conn.Password)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
