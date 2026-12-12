# Load Testing (`k6`)

Bộ script kiểm thử chịu tải cho **toan6789.vn**, nhắm tới mục tiêu **1,000+ học sinh thi đồng thời** (theo [ARCHITECTURE.md](../../ARCHITECTURE.md)).

## Cài đặt `k6` (macOS)
```bash
brew install k6
```

## Chạy thử (Smoke / Spike)
1. **Smoke nhanh (20 VUs) kiểm tra `/health`:**
   ```bash
   k6 run -e BASE_URL=http://localhost:8080 -e PEAK_VUS=20 --duration 15s tests/load/exam-spike.js
   ```

2. **Spike Test 1,000 học sinh vào phòng thi:**
   ```bash
   k6 run \
     -e BASE_URL=http://localhost:8080 \
     -e EXAM_ID=<exam-uuid> \
     -e AUTH_TOKEN=<student-jwt> \
     -e PEAK_VUS=1000 \
     tests/load/exam-spike.js
   ```

## Ngưỡng đạt (Thresholds)
- `http_req_failed < 1%`
- `p(95) http_req_duration < 500ms`
