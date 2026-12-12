# toan6789.vn — Nền tảng Học tập & Thi thử Toán Trực tuyến (Lớp 5–9)

Hệ thống quản lý bài giảng, ngân hàng câu hỏi, phòng thi trực tuyến chống gian lận và luyện tập Toán học chuyên sâu cho học sinh từ Lớp 5 đến Lớp 9.

## Tech Stack
- **Frontend:** Next.js 16 (App Router), React 19, Tailwind CSS 4, KaTeX + MathLive, TipTap, Vitest, Playwright (E2E).
- **Backend:** Go 1.27 (Gin), GORM + PostgreSQL (`pgvector`), Redis, `sony/gobreaker` (Circuit Breaker), Testcontainers.
- **Database Migrations:** Versioned SQL migrations nhúng trực tiếp (`backend/migrations/` + `cmd/migrate`).
- **Load Testing:** `k6` (`tests/load/exam-spike.js`).
- **Infrastructure:** Nginx Reverse Proxy, Docker & Docker Compose (`docker-compose.yml`, `docker-compose.prod.yml`).

## Cấu trúc Thư mục Chính
```text
toan6789.vn/
├── backend/
│   ├── cmd/
│   │   ├── api/            # Entrypoint API server
│   │   └── migrate/        # CLI chạy database migration (up/down/status)
│   ├── internal/
│   │   ├── cache/          # Redis helpers
│   │   ├── config/         # Env, DB & auto-migration setup
│   │   ├── handlers/       # HTTP Handlers (Gin)
│   │   ├── middleware/     # Auth, RBAC, Rate Limiter
│   │   ├── migrations/     # Versioned SQL migration runner
│   │   ├── models/         # GORM Models
│   │   ├── routes/         # Router setup
│   │   ├── services/       # Business logic, workers, AI/OCR, PayOS, Telegram
│   │   └── utils/          # JWT, circuit breakers, image cropper, Gemini pool
│   └── migrations/         # File SQL migration có version (.up.sql / .down.sql)
├── frontend/
│   ├── e2e/                # Playwright E2E specs
│   └── src/                # Next.js App Router, components, hooks, libs, tests
├── tests/load/             # k6 load test scripts
├── nginx/                  # Cấu hình Nginx reverse proxy
└── docs/                   # Tài liệu kiến trúc & luồng nghiệp vụ
```

## Khởi chạy Nhanh (Local Development)
1. **Khởi động PostgreSQL & Redis:**
   ```bash
   make up
   ```
2. **Chạy Backend & Migration:**
   ```bash
   make migrate-status
   make dev-backend
   ```
3. **Chạy Frontend:**
   ```bash
   make dev-frontend
   ```
   - Frontend: `http://localhost:3000`
   - Backend Health Check: `http://localhost:8080/health`

## Các lệnh kiểm thử & vận hành quan trọng
- **Backend tests:** `cd backend && go vet ./... && go test -count=1 ./...`
- **Frontend checks:** `cd frontend && npm run typecheck && npm run lint && npm run test:run && npm run build`
- **E2E tests:** `make test-e2e`
- **Load test (`k6`):** `make load-test`
- **Database migrations:** `make migrate-up`, `make migrate-down`, `make migrate-status`

## Tài liệu Liên quan
- [PRODUCT.md](file:///Users/modeptrai/Desktop/toan6789.vn/PRODUCT.md) — Đặc tả sản phẩm, vai trò người dùng và quy tắc nghiệp vụ.
- [ARCHITECTURE.md](file:///Users/modeptrai/Desktop/toan6789.vn/ARCHITECTURE.md) — Kiến trúc hệ thống, luồng chịu tải cao và bảo mật.
- [DESIGN.md](file:///Users/modeptrai/Desktop/toan6789.vn/DESIGN.md) — Design tokens và chuẩn giao diện Modern Academic.
