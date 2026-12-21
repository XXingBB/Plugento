#!/usr/bin/env node
// 零依赖 HTTP E2E smoke：登录 → 创建会话 → 删除会话。
// 用法: E2E_BASE_URL=http://localhost:8080 E2E_USERNAME=admin E2E_PASSWORD=... node smoke.mjs
import assert from 'node:assert/strict';

const BASE = process.env.E2E_BASE_URL || 'http://localhost:8080';
const USERNAME = process.env.E2E_USERNAME;
const PASSWORD = process.env.E2E_PASSWORD;
if (!USERNAME || !PASSWORD) {
  console.error('E2E_USERNAME and E2E_PASSWORD environment variables are required');
  process.exit(2);
}

async function json(response) {
  const text = await response.text();
  try { return JSON.parse(text); } catch { return text; }
}

async function main() {
  const login = await fetch(`${BASE}/api/v1/auth/login`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: USERNAME, password: PASSWORD }),
  });
  assert.equal(login.status, 200, `login status ${login.status}: ${await login.text()}`);
  const setCookie = login.headers.getSetCookie ? login.headers.getSetCookie() : [login.headers.get('set-cookie')];
  const cookie = setCookie.filter(Boolean)[0].split(';', 1)[0];

  const session = await fetch(`${BASE}/api/v1/sessions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ title: 'e2e smoke' }),
  });
  assert.equal(session.status, 200, `create session status ${session.status}`);
  const sessionId = (await json(session)).id;
  assert.ok(sessionId > 0, 'session id missing');

  const deleted = await fetch(`${BASE}/api/v1/sessions/${sessionId}`, { method: 'DELETE', headers: { Cookie: cookie } });
  assert.equal(deleted.status, 204, `delete session status ${deleted.status}`);
  console.log(`E2E smoke OK (session ${sessionId})`);
}

main().catch((error) => { console.error(error); process.exit(1); });
