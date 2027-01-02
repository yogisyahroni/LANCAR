# ============================================================
# TEMBUS — Makefile
# Shortcuts untuk task development sehari-hari
# ============================================================

.PHONY: help dev staging-local stop down reset migrate seed test test-scenarios lint check-line-budget logs ps shell-db

## ─────────────────────────────────────────────
## DEFAULT
## ─────────────────────────────────────────────
help: ## Tampilkan semua command yang tersedia
	@echo ""
	@echo "  TEMBUS — Available Commands"
	@echo "  ─────────────────────────────────────────"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'
	@echo ""

## ─────────────────────────────────────────────
## DOCKER
## ─────────────────────────────────────────────
dev: ## Start semua services (DB + Redis + semua backend)
	docker compose up -d --build
	@echo ""
	@echo "  ✅ Services running:"
	@echo "  Auth Service   → http://localhost:8081"
	@echo "  Admin Service  → http://localhost:3000"
	@echo "  Routing Svc    → http://localhost:8082"
	@echo ""

staging-local: ## Staging lokal satu perintah: compose, migrasi, seed, smoke, k6, E2E
	@bash scripts/staging-local.sh

stop: ## Stop semua services (tanpa hapus data)
	docker compose stop

down: ## Stop dan hapus containers (data tetap ada)
	docker compose down

reset: ## ⚠️  HAPUS SEMUA DATA dan restart dari awal
	@echo "⚠️  WARNING: Ini akan menghapus semua data database!"
	@read -p "Lanjutkan? (y/N): " confirm && [ "$$confirm" = "y" ] || exit 1
	docker compose down -v
	docker compose up -d --build

tools: ## Start services + Redis Commander UI (port 8085)
	docker compose --profile tools up -d

ps: ## Lihat status semua containers
	docker compose ps

logs: ## Tail logs semua services (Ctrl+C untuk stop)
	docker compose logs -f

logs-auth: ## Tail logs auth-service saja
	docker compose logs -f auth-service

logs-admin: ## Tail logs admin-service saja
	docker compose logs -f admin-service

logs-order: ## Tail logs order-service saja
	docker compose logs -f order-service

logs-db: ## Tail logs database saja
	docker compose logs -f db

## ─────────────────────────────────────────────
## DATABASE
## ─────────────────────────────────────────────
migrate: ## Jalankan semua migration pending (via goose lokal)
	goose -dir database/migrations postgres "$(DATABASE_URL)" up

migrate-status: ## Lihat status semua migration
	goose -dir database/migrations postgres "$(DATABASE_URL)" status

migrate-down: ## Rollback migration terakhir
	goose -dir database/migrations postgres "$(DATABASE_URL)" down

migrate-reset: ## ⚠️  Rollback SEMUA migration (hapus semua tabel)
	goose -dir database/migrations postgres "$(DATABASE_URL)" reset

migrate-docker: ## Jalankan migration via Docker (tidak perlu goose di lokal)
	docker compose --profile migrate run --rm migrate

shell-db: ## Buka psql shell ke database
	docker compose exec db psql -U postgres -d tembus

seed: ## Seed data referensi secara idempoten (butuh container db berjalan)
	docker compose exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$${POSTGRES_USER:-postgres}" -d "$${POSTGRES_DB:-tembus}"' < database/seed/seed.sql

## ─────────────────────────────────────────────
## TESTING
## ─────────────────────────────────────────────
# RH-009 butir 2. Target ini dulu berlabel "Jalankan semua tests" sementara
# hanya menjalankan empat dari empat belas layanan — dan yang terlewat justru
# payment-service dan merchant-service, dua yang paling mungkin merusak jalur
# uang. Tidak ada yang gagal, karena target yang diam-diam melewatkan pekerjaan
# terlihat sama persis dengan target yang mengerjakannya.
#
# Cakupannya sekarang dijaga `scripts/check-test-target-coverage.sh`, yang gagal
# bila ada layanan ber-test yang tidak dijalankan dari sini. Label tanpa
# mekanisme hanyalah klaim; skrip itu mekanismenya.
#
# SYARAT: order-service punya test integrasi yang SENGAJA gagal keras ketika
# TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL kosong — lihat komentar pada
# openRideAudioTestDB ("harus gagal keras di lokal yang lupa mengekspor DSN").
# Itu keputusan penulis test, bukan cacat, jadi DSN wajib diisi sebelum target
# ini dijalankan. Contoh:
#
#   TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/db?sslmode=disable' make test
test: ## Jalankan test SELURUH layanan (Go dan Node)
	@echo "→ Auth Service tests..."
	cd backend/auth-service && go test -timeout 5m ./...
	@echo "→ Ads Service tests..."
	cd backend/ads-service && go test -timeout 5m ./...
	@echo "→ Datalake Worker tests..."
	cd backend/datalake-worker && go test -timeout 5m ./...
	@echo "→ Developer Platform Service tests..."
	cd backend/developer-platform-service && go test -timeout 5m ./...
	@echo "→ Integration Gateway tests..."
	cd backend/integration-gateway && go test -timeout 5m ./...
	@echo "→ Merchant Service tests..."
	cd backend/merchant-service && go test -timeout 5m ./...
	@echo "→ Notification Service tests..."
	cd backend/notification-service && go test -timeout 5m ./...
	@echo "→ Order Service tests..."
	cd backend/order-service && go test -timeout 5m ./...
	@echo "→ Payment Service tests..."
	cd backend/payment-service && go test -timeout 5m ./...
	@echo "→ Routing Service tests..."
	cd backend/routing-service && go test -timeout 5m ./...
	@echo "→ Search Service tests..."
	cd backend/search-service && go test -timeout 5m ./...
	@echo "→ Support AI Service tests..."
	cd backend/support-ai-service && go test -timeout 5m ./...
	@echo "→ Admin Service tests..."
	cd backend/admin-service && npm test
	@echo "→ API Gateway tests..."
	cd backend/api-gateway && npm test

check-test-coverage: ## Gagal bila ada layanan ber-test yang tidak dijalankan `make test`
	@bash scripts/check-test-target-coverage.sh

test-auth: ## Test auth-service saja
	cd backend/auth-service && go test -v -timeout 5m ./...

test-admin: ## Test admin-service saja
	cd backend/admin-service && npm test

test-coverage: ## Test dengan coverage report (auth-service)
	cd backend/auth-service && go test -v -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

test-scenarios: ## Jalankan skenario multi-pihak (butuh TEMBUS_TEST_DATABASE_URL atau URL per service)
	@if [ -z "$$TEMBUS_TEST_DATABASE_URL" ] && { [ -z "$$TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL" ] || [ -z "$$TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL" ]; }; then \
		echo "ERROR: set TEMBUS_TEST_DATABASE_URL atau TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL + TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL; test skenario butuh PostgreSQL" >&2; \
		exit 1; \
	fi
	cd backend/order-service && go test -count=1 -timeout 10m -v ./internal/service -run 'TestRideAcceptRaceTwoDriversScenario|TestMerchantCourierHandoffDuplicateWebhookScenario'
	cd backend/payment-service && go test -count=1 -timeout 10m -v ./internal/handler -run 'TestRefundReplaySingleClaimSingleCreditScenario'
	cd backend/payment-service && go test -count=1 -timeout 10m -v ./internal/service -run 'TestWalletTopUp'

## ─────────────────────────────────────────────
## LINTING & SECURITY
## ─────────────────────────────────────────────
check-line-budget: ## Fail jika file kode baru > 300 baris atau file baseline bertambah
	@bash scripts/check-line-budget.sh

# Catatan: admin-service TIDAK punya skrip `lint` (package.json-nya berisi test,
# build, openapi:generate, …). `npm run lint` di sana dulu gagal dengan "Missing
# script", dan `|| true` yang menutupinya justru tidak jalan di cmd.exe Windows
# ("'true' is not recognized"), sehingga target ini merah karena sebab yang bukan
# kode. Pemeriksaan yang benar-benar tersedia adalah `tsc --noEmit` — sama dengan
# yang dipakai target `check-lint` — jadi itu yang dijalankan.
lint: check-line-budget check-test-coverage check-lint-coverage check-route-reachability-guard ## Jalankan semua linter
	@echo "→ Go lint (auth-service)..."
	cd backend/auth-service && go vet ./...
	@echo "→ Go lint (ads-service)..."
	cd backend/ads-service && go vet ./...
	@echo "→ Go lint (datalake-worker)..."
	cd backend/datalake-worker && go vet ./...
	@echo "→ Go lint (developer-platform-service)..."
	cd backend/developer-platform-service && go vet ./...
	@echo "→ Go lint (integration-gateway)..."
	cd backend/integration-gateway && go vet ./...
	@echo "→ Go lint (merchant-service)..."
	cd backend/merchant-service && go vet ./...
	@echo "→ Go lint (notification-service)..."
	cd backend/notification-service && go vet ./...
	@echo "→ Go lint (routing-service)..."
	cd backend/routing-service && go vet ./...
	@echo "→ Go lint (order-service)..."
	cd backend/order-service && go vet ./...
	@echo "→ Go lint (payment-service)..."
	cd backend/payment-service && go vet ./...
	@echo "→ Go lint (search-service)..."
	cd backend/search-service && go vet ./...
	@echo "→ Go lint (support-ai-service)..."
	cd backend/support-ai-service && go vet ./...
	@echo "→ Node typecheck (admin-service)..."
	cd backend/admin-service && npx tsc --noEmit
	@echo "→ Node lint (frontend)…"
	cd frontend && npm run lint

check-lint-coverage: ## Gagal bila ada layanan Go yang tidak di-vet `make lint`
	@bash scripts/check-lint-target-coverage.sh

sec-audit: ## Security audit Node.js dependencies
	cd frontend && npm audit --audit-level=high || true
	cd backend/admin-service && npm audit --audit-level=high || true

sec-go: ## Security scan Go code dengan gosec (butuh: go install github.com/securego/gosec/v2/cmd/gosec@latest)
	gosec ./backend/auth-service/...
	gosec ./backend/routing-service/...
	gosec ./backend/order-service/...

## ─────────────────────────────────────────────
## PRE-PUSH VALIDATION (WAJIB dijalankan sebelum git push)
## ─────────────────────────────────────────────
pre-push: ## Jalankan semua validasi pre-push (lengkap)
	@echo "═══════════════════════════════════════════"
	@echo "  PRE-PUSH VALIDATION"
	@echo "═══════════════════════════════════════════"
	@scripts/pre-push-check.sh

check-route-reachability-guard: ## Penjaga semantik scripts/route_reachability.mjs (tanpa build)
	@echo "→ penjaga keterjangkauan rute (semantik rewrite + klasifikasi)..."
	@node --test scripts/route_reachability.test.mjs

# Target ini BUTUH `backend/api-gateway/dist` karena skrip membaca kebijakan
# proxy hasil build — bukan menyalin daftar service sendiri. Membangunnya lebih
# dulu, dan berhenti dengan pesan jelas bila build gagal, supaya gerbang tidak
# merah karena alasan yang salah (artefak belum ada, bukan rute tak terjangkau).
check-route-reachability: check-route-reachability-guard ## Gagal bila ada panggilan klien tanpa jalur ke service pendaftar
	@echo "→ keterjangkauan rute (gateway vs pendaftaran service)..."
	@cd backend/api-gateway && (test -d dist || npm run build)
	@node scripts/route_reachability.mjs --check

check-lint: ## Cepat: errcheck seluruh layanan Go + migration + tsc (gagal keras, bukan vacuous)
	@bash scripts/check-lint.sh

lint-money-path: ## errcheck pada jalur uang + audit penelanan error (semua layanan backend)
	@echo "→ errcheck jalur uang (order-service: repository + service)..."
	@cd backend/order-service && golangci-lint run --disable-all --enable=errcheck \
		./internal/repository/... ./internal/service/...
	@$(MAKE) --no-print-directory money-path-swallow-audit

# Cakupan diperluas 2026-12-16: BUG-SWALLOW-002 menemukan 13 dari 14 penelanan error
# ternyata berada di payment-service, merchant-service, dan ads-service — bukan di
# order-service. Target lama hanya memindai order-service, sehingga penjaga ini tidak
# akan pernah menangkap regresi di tempat bug itu benar-benar muncul.
#
# Pola `_, _ =` juga ditambahkan: target lama hanya mengenali `_ = `, dan justru bentuk
# dengan dua nilai itulah yang menyembunyikan 14 tulisan database.
#
# Implementasinya pindah ke scripts/check-money-path-swallow.sh karena versi grep
# sebelumnya SELALU hijau di Windows: `grep` tidak ada di PATH, perintahnya gagal, lalu
# `|| echo "✅ ..."` melaporkan bersih tanpa memindai satu berkas pun.
money-path-swallow-audit: ## Cari penulisan DB yang error-nya dibuang di seluruh backend
	@echo "→ audit tulisan database yang error-nya dibuang (seluruh backend)..."
	@bash scripts/check-money-path-swallow.sh

## ─────────────────────────────────────────────
## BUILD
## ─────────────────────────────────────────────
build-auth: ## Build binary auth-service
	cd backend/auth-service && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o auth-service ./cmd/api/main.go

build-routing: ## Build binary routing-service
	cd backend/routing-service && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o routing-service ./main.go

build-order: ## Build binary order-service
	cd backend/order-service && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o order-service ./cmd/api

build-docker: ## Build semua Docker images lokal
	docker compose build

## ─────────────────────────────────────────────
## UTILITIES
## ─────────────────────────────────────────────
tidy: ## go mod tidy untuk semua Go services
	cd backend/auth-service && go mod tidy
	cd backend/routing-service && go mod tidy
	cd backend/order-service && go mod tidy

setup: ## First-time setup: copy .env, start services, migrate
	@if [ ! -f .env ]; then cp .env.example .env && echo "✅ .env dibuat dari .env.example"; fi
	$(MAKE) dev
	@echo "⏳ Menunggu DB siap..."
	sleep 10
	$(MAKE) migrate
	@echo ""
	@echo "🚀 TEMBUS dev environment siap!"
