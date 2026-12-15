.PHONY: dev-api dev-admin seed build test

# Local development: run `make dev-api` and `make dev-admin`, then open http://localhost:5173
# Default login: admin@example.com / ganti-password-ini (override with ADMIN_EMAIL / ADMIN_PASSWORD).
DEV_ENV = CMS_PUBLIC_URL=http://localhost:5173 MEDIA_PUBLIC_URL=http://localhost:8080/files \
	CMS_DB_PATH=data/cms.db LOCAL_MEDIA_DIR=data/media
ADMIN_EMAIL ?= admin@example.com
ADMIN_PASSWORD ?= ganti-password-ini
LANDING_PUBLIC ?= ../../compro-green-ridge-technics/public

dev-api:
	cd backend && $(DEV_ENV) ADMIN_EMAIL=$(ADMIN_EMAIL) ADMIN_PASSWORD=$(ADMIN_PASSWORD) go run ./cmd/grt-cms serve

dev-admin:
	cd admin && npm run dev

# Import the current landing page content (and upload its images) into an empty database.
seed:
	cd backend && $(DEV_ENV) go run ./cmd/grt-cms seed -assets $(LANDING_PUBLIC)

build:
	cd admin && npm ci && npm run build
	cd backend && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/grt-cms ./cmd/grt-cms

test:
	cd backend && go vet ./... && go test ./...
	cd admin && npm run typecheck
