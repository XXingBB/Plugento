# Frontend E2E

两类入口，均不写入真实凭据（用环境变量）：

```bash
# 零依赖 HTTP smoke：登录 → 创建会话 → 删除会话
E2E_BASE_URL=http://localhost:8080 E2E_USERNAME='<username>' E2E_PASSWORD='<password>' node frontend/e2e/smoke.mjs

# Playwright 管理端登录 smoke（需先在本目录 pnpm install && pnpm exec playwright install chromium）
cd frontend && pnpm install && cd e2e && E2E_BASE_URL=http://localhost:8080 E2E_USERNAME='<username>' E2E_PASSWORD='<password>' pnpm test
```

`playwright.config.ts` 的 baseURL 取 `E2E_BASE_URL`；`admin-login.spec.ts` 验证管理员登录后进入「插件管理」导航。
`smoke.mjs` 只依赖 Node 18+ fetch，可在 CI 或本机快速确认前后端联调。`E2E_USERNAME` 和 `E2E_PASSWORD` 必须由环境提供，代码不带默认凭据。
