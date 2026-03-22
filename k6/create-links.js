import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  scenarios: {
    create_links: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE || 50),
      timeUnit: '1s',
      duration: __ENV.DURATION || '30s',
      preAllocatedVUs: Number(__ENV.VUS || 20),
      maxVUs: Number(__ENV.MAX_VUS || 200),
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(50)<100', 'p(95)<300', 'p(99)<500'],
  },
};

const baseURL = __ENV.BASE_URL || 'http://localhost:8080';

export default function () {
  const payload = JSON.stringify({
    original_url: `${baseURL}/bench/create/${__VU}/${__ITER}?t=${Date.now()}`,
  });

  const res = http.post(`${baseURL}/api/v1/links`, payload, {
    headers: { 'Content-Type': 'application/json' },
  });

  check(res, {
    'status is 201': (r) => r.status === 201,
  });

  sleep(0.1);
}
