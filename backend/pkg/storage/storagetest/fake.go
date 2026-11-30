// Package storagetest starts an in-process S3-compatible server (gofakes3) for tests and the
// isolated E2E stack. It is never imported by the gateway.
package storagetest

import (
	"net/http/httptest"
	"strings"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

// Fake is a running in-memory S3 server.
type Fake struct {
	Server  *httptest.Server
	Backend *s3mem.Backend
}

// Endpoint returns host:port without scheme.
func (f *Fake) Endpoint() string { return strings.TrimPrefix(f.Server.URL, "http://") }

// Close stops the server.
func (f *Fake) Close() { f.Server.Close() }

// New starts a fake S3 server. Buckets are created on demand by clients (or via Backend).
func New() *Fake {
	be := s3mem.New()
	srv := httptest.NewServer(gofakes3.New(be).Server())
	return &Fake{Server: srv, Backend: be}
}

// ObjectExists reports whether the bucket holds the key.
func (f *Fake) ObjectExists(bucket, key string) bool {
	obj, err := f.Backend.HeadObject(bucket, key)
	return err == nil && obj != nil
}
