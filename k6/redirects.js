import http from 'k6/http';
import { check, sleep } from 'k6';

function encodeBase62(value) {
  const alphabet = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz';
  if (value === 0) {
    return '0';
  }

  let encoded = '';
  let current = value;
  while (current > 0) {
    encoded = alphabet[current % 62] + encoded;
    current = Math.floor(current / 62);
  }
  return encoded;
}

export const options = {
  scenarios: {
    redirects: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE || 500),
      timeUnit: '1s',
      duration: __ENV.DURATION || '30s',
      preAllocatedVUs: Number(__ENV.VUS || 50),
      maxVUs: Number(__ENV.MAX_VUS || 500),
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(50)<20', 'p(95)<100', 'p(99)<200'],
  },
};

const baseURL = __ENV.BASE_URL || 'http://localhost:8080';
const seedCount = Number(__ENV.SEED_COUNT || 100000);
const seedStartID = Number(__ENV.SEED_START_ID || 1);

export default function () {
  const id = seedStartID + Math.floor(Math.random() * seedCount);
  const shortCode = encodeBase62(id);
  const res = http.get(`${baseURL}/${shortCode}`, { redirects: 0 });

  check(res, {
    'status is 302': (r) => r.status === 302,
  });

  sleep(0.01);
}
