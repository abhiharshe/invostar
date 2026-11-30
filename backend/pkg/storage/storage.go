// Package storage is the object-storage abstraction used for attachments. The S3 implementation
// works against MinIO (default) and any S3-compatible service (AWS S3, Cloudflare R2, ...).
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotFound is returned by Get when the object does not exist.
var ErrNotFound = errors.New("storage: object not found")

// ObjectInfo describes a stored object.
type ObjectInfo struct {
	Size        int64
	ContentType string
}

// Store is the minimal object-store contract.
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	// Ping verifies credentials and that the bucket is reachable.
	Ping(ctx context.Context) error
}

// Config configures the S3-compatible store.
type Config struct {
	Provider  string // "minio" or "s3" (informational; both use the S3 protocol)
	Endpoint  string // host[:port], no scheme (a scheme is stripped and sets UseSSL)
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	UseSSL    bool
	PathStyle bool // true: endpoint/bucket/key (MinIO); false: bucket.endpoint (AWS virtual-host)
}

// S3Store implements Store with minio-go.
type S3Store struct {
	client *minio.Client
	bucket string
	region string

	bucketReady atomic.Bool
}

// NewS3 builds a store. It does not contact the server; the bucket is created lazily on first
// write (best effort) or by Ping.
func NewS3(cfg Config) (*S3Store, error) {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	useSSL := cfg.UseSSL
	switch {
	case strings.HasPrefix(endpoint, "https://"):
		endpoint, useSSL = strings.TrimPrefix(endpoint, "https://"), true
	case strings.HasPrefix(endpoint, "http://"):
		endpoint, useSSL = strings.TrimPrefix(endpoint, "http://"), false
	}
	endpoint = strings.TrimRight(endpoint, "/")
	if cfg.Provider == "s3" && endpoint == "" {
		endpoint = "s3.amazonaws.com"
		useSSL = true
	}
	if endpoint == "" {
		return nil, errors.New("storage: endpoint is required")
	}
	if cfg.Bucket == "" {
		return nil, errors.New("storage: bucket is required")
	}
	lookup := minio.BucketLookupAuto
	if cfg.PathStyle {
		lookup = minio.BucketLookupPath
	}
	cl, err := minio.New(endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       useSSL,
		Region:       cfg.Region,
		BucketLookup: lookup,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: client: %w", err)
	}
	return &S3Store{client: cl, bucket: cfg.Bucket, region: cfg.Region}, nil
}

func (s *S3Store) ensureBucket(ctx context.Context) error {
	ok, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("storage: cannot reach bucket %q: %w", s.bucket, err)
	}
	if ok {
		return nil
	}
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{Region: s.region}); err != nil {
		// Another writer may have created it meanwhile.
		if again, e2 := s.client.BucketExists(ctx, s.bucket); e2 == nil && again {
			return nil
		}
		return fmt.Errorf("storage: bucket %q does not exist and could not be created: %w", s.bucket, err)
	}
	return nil
}

func (s *S3Store) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if !s.bucketReady.Load() {
		if err := s.ensureBucket(ctx); err != nil {
			return err
		}
		s.bucketReady.Store(true)
	}
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("storage: put: %w", err)
	}
	return nil
}

func (s *S3Store) Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage: get: %w", err)
	}
	st, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		if code := minio.ToErrorResponse(err).Code; code == "NoSuchKey" || code == "NoSuchBucket" {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, fmt.Errorf("storage: stat: %w", err)
	}
	return obj, ObjectInfo{Size: st.Size, ContentType: st.ContentType}, nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("storage: delete: %w", err)
	}
	return nil
}

// Ping checks connectivity and credentials, creating the bucket when it is missing.
func (s *S3Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.ensureBucket(ctx)
}
