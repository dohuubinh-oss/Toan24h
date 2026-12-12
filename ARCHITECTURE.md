# 🏗️ Kiến trúc Hệ thống (System Architecture) - toan6789.vn

Tài liệu này mô tả kiến trúc tổng thể, quyết định công nghệ, cấu trúc thư mục và luồng dữ liệu cho dự án **toan6789.vn** – hệ thống quản lý học tập và thi thử Toán trực tuyến (Lớp 5–9). Kiến trúc tập trung vào hiệu năng chịu tải cao, bảo mật phòng thi và trải nghiệm học thuật chuẩn xác.

---

## 1. Tổng quan Hệ thống (System Overview)

Hệ thống cung cấp nền tảng phục vụ 3 vai trò (Roles) chính:
- **Admin**: Quản trị hệ thống, quản lý người dùng và cấu hình chung.
- **Teacher (Giáo viên)**: Đóng góp câu hỏi (Question Bank), cấu hình và tạo đề thi thủ công, quản lý kỳ thi, theo dõi kết quả và xuất đề thi (PDF).
- **Student (Học sinh)**: Đăng nhập, tham gia thi trực tuyến trên hệ thống, xem lại kết quả.

**Các yêu cầu phi chức năng cốt lõi (Non-functional Requirements)**:
- **Chịu tải cao (High Concurrency)**: Xử lý mượt mà lượng truy cập đột biến (Spike traffic) lên tới hơn 1,000+ học sinh thi đồng loạt.
- **Tính toàn vẹn & Chống gian lận**: Lưu trữ lịch sử thao tác (audit log) và chống thoát trang.
- **Hỗ trợ học thuật**: Hiển thị chính xác đa phương tiện và công thức Toán học (LaTeX/MathJax).

---

## 2. Tech Stack Chi tiết

Hệ thống sử dụng kiến trúc tách tầng tối ưu cho hiệu năng và khả năng mở rộng:

| Thành phần | Công nghệ sử dụng | Mục đích & Lý do lựa chọn |
| :--- | :--- | :--- |
| **Frontend** | **Next.js 16** (App Router), React 19, Tailwind CSS 4 | Hỗ trợ Server/Client rendering linh hoạt, tối ưu SEO, tích hợp KaTeX + MathLive để hiển thị và nhập công thức Toán. |
| **Backend** | **Go 1.27** (Gin) | Xử lý đồng thời (goroutines) hiệu quả, memory footprint thấp, phù hợp cho High Concurrency (1,000+ users). |
| **Database** | **PostgreSQL 15** (`pgvector`) + GORM | CSDL quan hệ đảm bảo tính nhất quán (ACID), hỗ trợ vector search cho RAG FAQ, quản lý thay đổi qua versioned SQL migrations. |
| **Cache & Queue** | **Redis 7** | Lưu trữ phiên tạm (QR mobile upload), khóa phân tán cronjob, leaderboard (Sorted Sets), và hàng đợi bất đồng bộ cho Audit Logs. |
| **Proxy / LB** | **Nginx** | Reverse proxy, SSL Termination, phục vụ file tĩnh và Rate Limiting. |
| **Testing & Ops** | **Vitest, Playwright, k6, Docker** | Kiểm thử unit/integration (Testcontainers), E2E, load test 1,000 VUs và đóng gói môi trường đồng nhất. |

---

## 3. Kiến trúc Tổng thể (System Context Diagram)

Sơ đồ mô tả sự tương tác giữa các thành phần trong hệ thống:

```mermaid
graph TD
    Client[Browser / Client] -->|HTTPS| Nginx[Nginx Reverse Proxy]
    
    subgraph Frontend Tier
        Nginx -->|Static Assets / Page load| NextJS[Next.js Frontend]
    end
    
    subgraph Backend Tier
        Nginx -->|API Requests| GoBackend[Go Backend API]
        NextJS -->|Server Actions / API| GoBackend
    end
    
    subgraph Data Tier
        GoBackend <-->|Read / Write| Postgres[(PostgreSQL DB)]
        GoBackend <-->|Cache / Queue / Session| Redis[(Redis Cache)]
    end
```

---

## 4. Cấu trúc thư mục (Directory Structure)

Dự án áp dụng **Feature-based** cho Frontend và **Clean Architecture (3-layer)** cho Backend Go:

```text
toan6789.vn/
├── frontend/             # Next.js 16 App Router + React 19
│   ├── e2e/              # Playwright E2E specs
│   └── src/
│       ├── app/          # Routing pages ((auth), (fullscreen), (main))
│       ├── components/   # Reusable UI components (KaTeX, MathLive, TipTap)
│       ├── hooks/        # Custom React hooks
│       ├── lib/          # Utilities, API fetchers, progression logic
│       └── types/        # TypeScript interfaces & definitions
├── backend/              # Go 1.27 + Gin
│   ├── cmd/
│   │   ├── api/          # API server entrypoint
│   │   └── migrate/      # Versioned migration CLI
│   ├── internal/         # Private application code
│   │   ├── cache/        # Redis helpers
│   │   ├── config/       # Env, DB & migration setup
│   │   ├── handlers/     # HTTP Handlers
│   │   ├── middleware/   # Auth, RBAC, Rate Limiting
│   │   ├── migrations/   # Embedded SQL migration runner
│   │   ├── models/       # Database Entities
│   │   ├── routes/       # Route definitions
│   │   ├── services/     # Business Logic, Workers, AI/OCR, PayOS, Telegram
│   │   └── utils/        # JWT, Circuit Breakers, Image tools
│   └── migrations/       # Versioned SQL files (.up.sql / .down.sql)
├── tests/load/           # k6 spike/load test scripts
├── nginx/                # Nginx reverse proxy configs
└── docs/                 # Tài liệu kiến trúc & luồng nghiệp vụ
```

---

## 5. Thiết kế luồng xử lý và Luồng dữ liệu (Data Flow)

Để giải quyết bài toán nút thắt cổ chai (bottleneck) tại Database khi chịu tải cao, kiến trúc luân chuyển dữ liệu như sau:

### 5.1. Luồng Tải Đề Thi (Spike Read Traffic)

```mermaid
sequenceDiagram
    participant S as Student Client
    participant API as Go Backend
    participant R as Redis
    participant DB as PostgreSQL

    S->>API: GET /api/exams/:id
    API->>R: Lấy đề thi từ Cache
    alt Cache HIT
        R-->>API: Trả về dữ liệu đề thi (JSON)
    else Cache MISS (Hoặc được Pre-warm từ trước)
        API->>DB: Query thông tin đề thi
        DB-->>API: Trả về dữ liệu
        API->>R: Lưu vào Cache (TTL)
    end
    API-->>S: Trả về đề thi cho học sinh (Đã giấu đáp án đúng)
```

### 5.2. Luồng Nộp Bài & Lưu Audit Log (Spike Write Traffic)

Sử dụng cơ chế **Asynchronous Batching** để không làm nghẽn Database:

```mermaid
sequenceDiagram
    participant S as Student Client
    participant API as Go Backend
    participant R as Redis Queue
    participant W as Background Worker
    participant DB as PostgreSQL

    %% Nhận Log sự kiện (Tab switch, click)
    S->>API: Gửi Event (Chuyển tab / Mất focus)
    API->>R: Đẩy Event vào Queue (LPUSH)
    API-->>S: Trả về 200 OK (Rất nhanh)

    %% Nộp bài thi
    S->>API: Nộp bài thi (Submissions)
    API->>API: Tính điểm dựa trên đáp án gốc (in-memory hoặc Redis)
    API->>DB: Lưu điểm vào bảng `submissions`
    API-->>S: Trả về kết quả điểm số

    %% Background worker xử lý Log
    loop Mỗi 2 giây hoặc đạt 100 logs
        W->>R: Lấy Batch Logs (RPOP)
        W->>DB: Bulk Insert Logs vào bảng `audit_logs`
    end
```

---

## 6. Thiết kế các Module Cốt lõi khác

### 6.1. Module Xuất PDF
- **Yêu cầu**: Cần xuất đề thi ra file PDF để giáo viên in ấn.
- **Giải pháp Kiến trúc**: Backend Go sẽ tạo ra bản HTML thuần chứa nội dung LaTeX. Sử dụng thư viện Headless Browser (`chromedp` trong Go hoặc 1 microservice Node.js Puppeteer siêu nhẹ) để render trang HTML thành PDF. File PDF có thể được lưu trữ tạm thời và trả URL về cho người dùng qua Nginx.

### 6.2. Cấu trúc Database (Schema Sơ bộ)
- `users`: (ID, Role, Username, PasswordHash)
- `questions`: (ID, Content_LaTeX, Media_URL, Options_JSON, Correct_Option)
- `exams`: (ID, Title, Config, State)
- `exam_questions`: Bảng trung gian (Exam_ID, Question_ID)
- `submissions`: (ID, Exam_ID, Student_ID, Score, Start_Time, Submit_Time)
- `audit_logs`: (ID, Submission_ID, Event_Type, Meta_Data)

### 6.3. Bảo mật (Security & Authorization)
- Sử dụng **Stateless JWT** lưu trong **HttpOnly Cookie** để ngăn ngừa tấn công XSS.
- Phân quyền (RBAC) xử lý ở lớp Middleware của Golang.
- Dữ liệu `Correct_Option` (Đáp án đúng) tuyệt đối không bao giờ được gửi qua API cấp phát đề thi cho học sinh. Việc chấm điểm chỉ thực hiện ở phía Server (Backend). 
