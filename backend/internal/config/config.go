// Package config reads the CMS configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr          string // HTTP listen address, e.g. ":8080"
	PublicURL     string // External URL of the CMS, e.g. "https://cms.gr-tech.id"
	DatabasePath  string
	SecureCookies bool
	TrustProxy    bool // Use X-Forwarded-For from the reverse proxy (Caddy) as the client IP.
	SessionTTL    time.Duration
	IdleTimeout   time.Duration

	// Storage: "local" or "r2".
	StorageDriver  string
	LocalMediaDir  string
	MediaPublicURL string // Base URL images are served from (local storage: <CMS_PUBLIC_URL>/files).
	R2AccountID    string
	R2AccessKey    string
	R2SecretKey    string
	R2Bucket       string
	R2Endpoint     string // Optional override, defaults to https://<account>.r2.cloudflarestorage.com

	MaxUploadBytes int64
	MaxImageWidth  int

	// Called after content is published so the landing page refreshes.
	RevalidateURL    string
	RevalidateSecret string

	// The development site (Vercel). The token unlocks its content and is also
	// sent when asking that site to refresh. Without a token it is switched off.
	DevToken         string
	DevRevalidateURL string

	// Creates the first admin when the users table is empty.
	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	BootstrapAdminName     string
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func Load() (Config, error) {
	c := Config{
		Addr:                   env("CMS_ADDR", ":8080"),
		PublicURL:              strings.TrimRight(env("CMS_PUBLIC_URL", "http://localhost:8080"), "/"),
		DatabasePath:           env("CMS_DB_PATH", "data/cms.db"),
		StorageDriver:          env("STORAGE_DRIVER", "local"),
		LocalMediaDir:          env("LOCAL_MEDIA_DIR", "data/media"),
		MediaPublicURL:         strings.TrimRight(env("MEDIA_PUBLIC_URL", ""), "/"),
		R2AccountID:            env("R2_ACCOUNT_ID", ""),
		R2AccessKey:            env("R2_ACCESS_KEY_ID", ""),
		R2SecretKey:            env("R2_SECRET_ACCESS_KEY", ""),
		R2Bucket:               env("R2_BUCKET", ""),
		R2Endpoint:             env("R2_ENDPOINT", ""),
		RevalidateURL:          env("REVALIDATE_URL", ""),
		RevalidateSecret:       env("REVALIDATE_SECRET", ""),
		DevToken:               env("DEVELOPMENT_TOKEN", ""),
		DevRevalidateURL:       env("DEVELOPMENT_REVALIDATE_URL", ""),
		BootstrapAdminEmail:    env("ADMIN_EMAIL", ""),
		BootstrapAdminPassword: env("ADMIN_PASSWORD", ""),
		BootstrapAdminName:     env("ADMIN_NAME", "Administrator"),
		SessionTTL:             7 * 24 * time.Hour,
		IdleTimeout:            24 * time.Hour,
	}
	var err error
	if c.SecureCookies, err = strconv.ParseBool(env("SECURE_COOKIES", strconv.FormatBool(strings.HasPrefix(c.PublicURL, "https://")))); err != nil {
		return c, fmt.Errorf("SECURE_COOKIES: %w", err)
	}
	if c.TrustProxy, err = strconv.ParseBool(env("TRUST_PROXY", "false")); err != nil {
		return c, fmt.Errorf("TRUST_PROXY: %w", err)
	}
	maxMB, err := strconv.Atoi(env("MAX_UPLOAD_MB", "15"))
	if err != nil || maxMB < 1 {
		return c, errors.New("MAX_UPLOAD_MB must be a positive integer")
	}
	c.MaxUploadBytes = int64(maxMB) << 20
	if c.MaxImageWidth, err = strconv.Atoi(env("MAX_IMAGE_WIDTH", "2400")); err != nil || c.MaxImageWidth < 320 {
		return c, errors.New("MAX_IMAGE_WIDTH must be an integer >= 320")
	}

	switch c.StorageDriver {
	case "local":
		if c.MediaPublicURL == "" {
			c.MediaPublicURL = c.PublicURL + "/files"
		}
	case "r2":
		var missing []string
		for name, v := range map[string]string{"R2_ACCOUNT_ID": c.R2AccountID, "R2_ACCESS_KEY_ID": c.R2AccessKey, "R2_SECRET_ACCESS_KEY": c.R2SecretKey, "R2_BUCKET": c.R2Bucket, "MEDIA_PUBLIC_URL": c.MediaPublicURL} {
			if v == "" {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			return c, fmt.Errorf("STORAGE_DRIVER=r2 requires %s", strings.Join(missing, ", "))
		}
		if c.R2Endpoint == "" {
			c.R2Endpoint = c.R2AccountID + ".r2.cloudflarestorage.com"
		}
		c.R2Endpoint = strings.TrimPrefix(strings.TrimPrefix(c.R2Endpoint, "https://"), "http://")
	default:
		return c, fmt.Errorf("STORAGE_DRIVER must be local or r2, got %q", c.StorageDriver)
	}
	if c.RevalidateURL != "" && len(c.RevalidateSecret) < 16 {
		return c, errors.New("REVALIDATE_SECRET must be at least 16 characters when REVALIDATE_URL is set")
	}
	if c.DevToken != "" && len(c.DevToken) < 32 {
		return c, errors.New("DEVELOPMENT_TOKEN must be at least 32 characters")
	}
	if c.DevRevalidateURL != "" && c.DevToken == "" {
		return c, errors.New("DEVELOPMENT_REVALIDATE_URL requires DEVELOPMENT_TOKEN")
	}
	return c, nil
}
