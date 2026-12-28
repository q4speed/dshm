# Run from server/ or use make -C server <target>.
-include .local/env.mk
GO ?= go
VERSION := $(strip $(shell cat VERSION))
BINARY := dist/$(VERSION)/1panel-dsh
FRONTEND := pnpm --dir frontend
.PHONY: install format check check-backend check-frontend check-web check-go build run dev-backend dev-frontend dev-api dev-web test-db e2e new-migration migrate-status migrate init-admin verify

install:
	$(GO) mod download
	$(FRONTEND) install --frozen-lockfile

format:
	gofmt -w backend tests scripts
	$(FRONTEND) format

.PHONY: check-licenses
check-licenses:
	$(GO) mod verify
	node scripts/licenses.mjs

check: check-licenses check-backend check-frontend
check-backend:
	sh scripts/go-check.sh
check-frontend:
	$(FRONTEND) api:check
	$(FRONTEND) format:check
	$(FRONTEND) lint
	$(FRONTEND) typecheck
	$(FRONTEND) test

.PHONY: build-frontend prepare-webui
build-frontend: check-licenses
	$(FRONTEND) build

# Replace the generated tree so old hashed assets cannot enter the next binary.
prepare-webui: build-frontend
	test -s frontend/dist/portal/index.html && test -s frontend/dist/console/console.html
	rm -rf backend/webui/dist
	mkdir -p backend/webui/dist
	cp -R frontend/dist/portal frontend/dist/console backend/webui/dist/

build: prepare-webui
	$(GO) build -trimpath -tags webui -ldflags "-X main.version=$(VERSION)" -o $(BINARY) ./backend/cmd/1panel-dsh
	cp ../LICENSE dist/$(VERSION)/LICENSE
	node scripts/licenses.mjs --notices dist/$(VERSION)

run: build
	$(BINARY) serve

dev-backend:
	$(GO) run ./backend/cmd/1panel-dsh serve

dev-frontend:
	$(FRONTEND) dev

# Keep the original developer commands available.
check-go: check-backend
check-web: check-frontend
dev-api: dev-backend
dev-web: dev-frontend

new-migration:
	sh scripts/new-migration.sh

migrate-status:
	$(GO) run ./backend/cmd/1panel-dsh migrate-status

migrate:
	$(GO) run ./backend/cmd/1panel-dsh migrate

init-admin:
	$(GO) run ./backend/cmd/1panel-dsh init-admin

test-db:
	$(GO) run ./backend/cmd/1panel-dsh check-db

.PHONY: db-verify
db-verify:
	$(GO) test -tags dbverify -count=1 -v -run '^TestDraft' ./scripts/dbdev ./tests/integration

verify: check e2e

e2e: build
	$(GO) test -count=1 -tags webui ./tests/offline
	$(FRONTEND) e2e

.PHONY: dev-accounts verify-accounts
dev-accounts: build-frontend
	$(GO) run ./scripts/devserver $(DEVSERVER_ARGS)

verify-accounts: build
	$(GO) test -tags 'dbverify webui' -count=1 -v -run '^TestDraft' ./scripts/dbdev ./tests/integration
