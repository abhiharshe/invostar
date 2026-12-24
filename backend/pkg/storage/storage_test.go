package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/invostar/invostar/pkg/storage"
	"github.com/invostar/invostar/pkg/storage/storagetest"
)

func newStore(t *testing.T, f *storagetest.Fake, bucket string) *storage.S3Store {
	t.Helper()
	s, err := storage.NewS3(storage.Config{
		Provider: "minio", Endpoint: f.Endpoint(), Bucket: bucket, Region: "us-east-1",
		AccessKey: "test", SecretKey: "testsecret", PathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPutGetDeletePing(t *testing.T) {
	f := storagetest.New()
	defer f.Close()
	s := newStore(t, f, "attachments")
	ctx := context.Background()

	if err := s.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	data := []byte("hello object storage")
	if err := s.Put(ctx, "org/1/a", bytes.NewReader(data), int64(len(data)), "text/plain"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if !f.ObjectExists("attachments", "org/1/a") {
		t.Fatal("object not in fake bucket")
	}
	rc, info, err := s.Get(ctx, "org/1/a")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, data) || info.Size != int64(len(data)) || info.ContentType != "text/plain" {
		t.Fatalf("Get mismatch: %q %+v", got, info)
	}
	if err := s.Delete(ctx, "org/1/a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if f.ObjectExists("attachments", "org/1/a") {
		t.Fatal("object still present after delete")
	}
	if _, _, err := s.Get(ctx, "org/1/a"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get after delete = %v, want ErrNotFound", err)
	}
}

func TestPutAutoCreatesMissingBucket(t *testing.T) {
	f := storagetest.New()
	defer f.Close()
	s := newStore(t, f, "fresh-bucket")
	// No Ping and no bucket: first Put must create it.
	if err := s.Put(context.Background(), "k", bytes.NewReader([]byte("x")), 1, "text/plain"); err != nil {
		t.Fatalf("Put on missing bucket: %v", err)
	}
	if !f.ObjectExists("fresh-bucket", "k") {
		t.Fatal("bucket/object not created")
	}
}

func TestPingUnreachableGivesError(t *testing.T) {
	s, err := storage.NewS3(storage.Config{Endpoint: "127.0.0.1:1", Bucket: "b", AccessKey: "a", SecretKey: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Ping(context.Background()); err == nil {
		t.Fatal("expected error for unreachable endpoint")
	}
}

func TestNewS3Validation(t *testing.T) {
	if _, err := storage.NewS3(storage.Config{Bucket: "b"}); err == nil {
		t.Fatal("endpoint required")
	}
	if _, err := storage.NewS3(storage.Config{Endpoint: "x:9000"}); err == nil {
		t.Fatal("bucket required")
	}
	if _, err := storage.NewS3(storage.Config{Provider: "s3", Bucket: "b"}); err != nil {
		t.Fatalf("s3 provider should default endpoint: %v", err)
	}
}
