import http from 'k6/http'
import { check, sleep } from 'k6'

/**
 * k6 Spike & High-Concurrency Load Test for toan6789.vn
 *
 * Usage:
 *   k6 run tests/load/exam-spike.js
 *   k6 run -e BASE_URL=http://localhost:8080 -e EXAM_ID=<uuid> -e AUTH_TOKEN=<jwt> tests/load/exam-spike.js
 */

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080'
const EXAM_ID = __ENV.EXAM_ID || ''
const AUTH_TOKEN = __ENV.AUTH_TOKEN || ''
const PEAK_VUS = Number(__ENV.PEAK_VUS || 1000)
const IS_SMOKE = __ENV.SMOKE === 'true'

export const options = {
  stages: IS_SMOKE
    ? [
        { duration: '5s', target: Math.min(20, PEAK_VUS) },
        { duration: '10s', target: Math.min(20, PEAK_VUS) },
        { duration: '5s', target: 0 },
      ]
    : [
        { duration: '30s', target: Math.min(100, PEAK_VUS) },
        { duration: '1m', target: PEAK_VUS }, // Spike to 1,000 concurrent students
        { duration: '1m', target: PEAK_VUS }, // Sustain peak load
        { duration: '30s', target: 0 },       // Ramp down
      ],
  thresholds: {
    http_req_failed: ['rate<0.01'],     // < 1% error rate
    http_req_duration: ['p(95)<500'],   // 95% of requests under 500ms
  },
}

export default function () {
  // 1. Health check endpoint
  const healthRes = http.get(`${BASE_URL}/health`)
  check(healthRes, {
    'health status is 200': (r) => r.status === 200,
  })

  // 2. If EXAM_ID and AUTH_TOKEN are provided, simulate authenticated exam fetch & anti-cheat event
  if (EXAM_ID && AUTH_TOKEN) {
    const headers = {
      Authorization: `Bearer ${AUTH_TOKEN}`,
      'Content-Type': 'application/json',
    }

    const examRes = http.get(`${BASE_URL}/api/v1/exams/${EXAM_ID}`, { headers })
    check(examRes, {
      'exam fetch status is 200': (r) => r.status === 200,
      'exam hides correct_option': (r) => !r.body.includes('correct_option'),
    })

    const cheatPayload = JSON.stringify({
      examId: EXAM_ID,
      eventType: 'tab_switch',
      timestamp: new Date().toISOString(),
    })
    const cheatRes = http.post(`${BASE_URL}/api/v1/exams/${EXAM_ID}/anti-cheat`, cheatPayload, { headers })
    check(cheatRes, {
      'anti-cheat accepted (200/202)': (r) => r.status === 200 || r.status === 202,
    })
  }

  sleep(1)
}
