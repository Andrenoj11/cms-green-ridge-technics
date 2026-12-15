// Package storage saves media files to the local disk or to Cloudflare R2.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/gr-tech/grt-cms/internal/config"
)

type Storage interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Delete(ctx context.Context, key string) error
	URL(key string) string
	// LocalDir is the directory served at /files, or "" for remote storage.
	LocalDir() string
}

func New(c config.Config) (Storage, error) {
	switch c.StorageDriver {
	case "r2":
		client, err := minio.New(c.R2Endpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(c.R2AccessKey, c.R2SecretKey, ""),
			Secure: true,
			Region: "auto",
		})
		if err != nil {
			return nil, fmt.Errorf("r2 client: %w", err)
		}
		return &r2{client: client, bucket: c.R2Bucket, base: c.MediaPublicURL}, nil
	default:
		if err := os.MkdirAll(c.LocalMediaDir, 0o750); err != nil {
			return nil, err
		}
		dir, err := filepath.Abs(c.LocalMediaDir)
		if err != nil {
			return nil, err
		}
		return &local{dir: dir, base: c.MediaPublicURL}, nil
	}
}

func validKey(key string) error {
	if key == "" || strings.Contains(key, "..") || strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\\\x00") {
		return errors.New("invalid storage key")
	}
	return nil
}

type local struct{ dir, base string }

func (l *local) path(key string) (string, error) {
	if err := validKey(key); err != nil {
		return "", err
	}
	return filepath.Join(l.dir, filepath.FromSlash(key)), nil
}

func (l *local) Put(_ context.Context, key, _ string, body []byte) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, body, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (l *local) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l *local) URL(key string) string { return l.base + "/" + key }
func (l *local) LocalDir() string      { return l.dir }

type r2 struct {
	client *minio.Client
	bucket string
	base   string
}

func (r *r2) Put(ctx context.Context, key, contentType string, body []byte) error {
	if err := validKey(key); err != nil {
		return err
	}
	_, err := r.client.PutObject(ctx, r.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType: contentType,
		// Keys are unique per upload, so files never change and can be cached forever.
		CacheControl: "public, max-age=31536000, immutable",
	})
	return err
}

func (r *r2) Delete(ctx context.Context, key string) error {
	if err := validKey(key); err != nil {
		return err
	}
	return r.client.RemoveObject(ctx, r.bucket, key, minio.RemoveObjectOptions{})
}

func (r *r2) URL(key string) string { return r.base + "/" + key }
func (r *r2) LocalDir() string      { return "" }
