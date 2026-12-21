import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const USERNAME = __ENV.LOADTEST_USERNAME;
const PASSWORD = __ENV.LOADTEST_PASSWORD;
if (!USERNAME || !PASSWORD) {
  throw new Error('LOADTEST_USERNAME and LOADTEST_PASSWORD environment variables are required');
}

const runStart = new Trend('run_start_duration', true);
const flowFail = new Rate('chat_flow_fail_rate');

export const options = {
  vus: Number(__ENV.VUS || 10),
  duration: __ENV.DURATION || '30s',
  thresholds: {
    checks: ['rate>0.99'],
    chat_flow_fail_rate: ['rate<0.01'],
    run_start_duration: ['p(95)<2000'],
  },
};

export default function chatFlow() {
  const login = http.post(`${BASE_URL}/api/v1/auth/login`, JSON.stringify({ username: USERNAME, password: PASSWORD }), {
    headers: { 'Content-Type': 'application/json' },
    tags: { name: 'login' },
  });
  const ok = check(login, { 'login 200': (r) => r.status === 200 });

  if (!ok) {
    flowFail.add(1);
    sleep(1);
    return;
  }

  const session = http.post(`${BASE_URL}/api/v1/sessions`, JSON.stringify({ title: 'loadtest' }), {
    headers: { 'Content-Type': 'application/json' },
    tags: { name: 'create_session' },
  });
  if (!check(session, { 'session 200': (r) => r.status === 200 })) {
    flowFail.add(1);
    sleep(1);
    return;
  }
  const sessionId = JSON.parse(session.body).id;

  const started = http.post(`${BASE_URL}/api/v1/sessions/${sessionId}/runs`, JSON.stringify({ content: '压测消息' }), {
    headers: { 'Content-Type': 'application/json' },
    tags: { name: 'start_run' },
  });
  runStart.add(started.timings.duration);
  const runOk = check(started, { 'run start 200': (r) => r.status === 200 });
  flowFail.add(runOk ? 0 : 1);
  sleep(1);
}
