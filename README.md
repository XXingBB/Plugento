<div align="center">

# Plugento

**插件化企业 Agent 工作台底座** —— 把企业已有系统接成插件，让业务人员用一句话把活干完。

[![Version](https://img.shields.io/badge/version-0.0.1--rc.1-2563eb)](https://github.com/xiaou61/Plugento/releases/tag/v0.0.1-rc.1)
[![CI](https://github.com/xiaou61/Plugento/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/xiaou61/Plugento/actions/workflows/ci.yml)
[![Java](https://img.shields.io/badge/Java-25-orange)](backend/pom.xml)
[![Node](https://img.shields.io/badge/Node-20%2B-3c873a)](frontend/package.json)
[![Go](https://img.shields.io/badge/Go-1.26.2-00add8)](gateway/go.mod)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[演示副本](demo/rc1-walkthrough/README.md) · [设计规范（spec）](spec/README.md) · [插件开发指南](docs/plugin-development.md) · [发布记录](https://github.com/xiaou61/Plugento/releases)

</div>

---

## 为什么是 Plugento（Why）

企业要把 Agent 真正用起来，通常卡在四件事上：

- **系统割裂**：Excel、ERP、OA、财务、工单各有一套数据和权限，每接一个系统就要重写一遍 Agent 编排与鉴权。
- **过程不可控**：Agent 一旦查数据、写文件、改业务单，谁确认过、用了什么凭据、改了什么都说不清。
- **能力易锁定**：模型、工具协议、运行方式迭代很快，把厂商 SDK 和业务逻辑写死在一起，后面很难替换。
- **落地门槛高**：没有管理后台、成员权限、审计与运行追踪，只能停在 Demo 阶段。

**Plugento 的答案**：一个微内核 + 全可插拔槽位的企业 Agent 工作台。

- **微内核 + 14 个可替换槽位**：Harness、模型、工具、上下文、策略、存储、渠道、执行器、身份、扩展来源、遥测、UI 等能力都有契约与默认实现，可按需切换。
- **工具调用统一受控**：所有工具经 `ToolGateway`（策略判定 → 人工确认 → 执行 → 产物登记 → 事件推送）；`community` 插件连只读工具也要确认，写操作必须用户确认后才执行。
- **插件化接入**：Excel 等本地插件、zip 上传/回滚/卸载、MCP 网关接入包、Python / TypeScript / Java 多语言 SDK，让业务系统变成可插拔能力。
- **模型与执行底座可替换**：OpenAI 兼容模型、独立模型路由网关（多 Provider/Key/路由/回退）、外部 Claude Code / Codex / Pi 运行底座（ACP + Docker 沙箱），不占用核心槽位。
- **可审计、可追踪、可运维**：审计与 Trace 分离；所有写操作与登录失败入审计（敏感字段自动打码），运行过程有步骤瀑布/事件/Trace ID，支持 OTLP 与 7/30/90 天分级保留。

> 面向需要把 Agent 落到真实业务里的团队：IT/实施在管理端配置模型、插件、Agent、运行底座与治理规则；业务人员在白蓝简约的工作台里上传文件、对话、确认写操作并下载产物。

## 演示副本

用一个完整业务场景 —— **「月末供应商对账」** —— 串起成员、技能、模型、槽位、插件生命周期、MCP 网关、模型路由网关、Agent 三层向导、工作台工具确认、外部 Claude Code 底座、定时任务、运行追踪与操作日志审计：

- 演示剧本（37 页可翻页幻灯片 + PDF）：[`demo/rc1-walkthrough/`](demo/rc1-walkthrough/README.md)
- 逐页旁白脚本：[`narration.md`](demo/rc1-walkthrough/narration.md)
- 功能覆盖对照与实测记录：[`feature-coverage.md`](demo/rc1-walkthrough/feature-coverage.md)、[`verification.md`](demo/rc1-walkthrough/verification.md)

<p align="center">
  <img src="demo/rc1-walkthrough/images/18-run-done.png" alt="工作台月末对账：工具步骤、两次人工确认与产物下载" width="820">
</p>

## 核心能力（0.0.1-rc.1）

### 工作台与多 Agent

- **多 Agent 与技能市场**：工作区可维护多个 Agent（三步向导、图标上传、模板市场），每个 Agent 可组合多个技能并限定可用插件（`plugin_keys`）；示例内置 5 个 Agent 模板与 5 个技能模板。
- **流式会话与过程可见**：SSE 流式返回文本，工具调用以步骤卡片实时展示（入参/结果/耗时），写操作前弹出确认卡，产物在右侧下载。
- **文件与产物**：上传 Excel/CSV 等附件，插件产出文件经 `ArtifactCollector` 登记并可下载。

### 插件与 14 个可替换槽位

- **全部 14 个槽位有契约与默认实现**：HARNESS / MCP_HOST / TOOL_PROVIDER / MODEL_PROVIDER / FILE_STORAGE / CONTEXT / CHANNEL / TRIGGER / EXECUTOR / POLICY / IDENTITY / EXTENSION_SOURCE / TELEMETRY / UI；管理端「槽位绑定」按作用域分组展示，多实现槽位可点击切换。
- **扩展生命周期**：manifest 校验、zip 安装（≤20MB、防路径逃逸）、`.versions` 归档与版本回滚、启停、卸载（工作区安全）、`config` schema 与 secret 加密不回显、`PLUGENTO_CONFIG_<key>` 注入插件进程、stderr 环形日志与健康查询。
- **多语言 SDK**：Java 宿主扩展 SDK、Python / TypeScript / Java MCP stdio 插件 SDK、渠道 SDK、`@plugento/plugin-ui` iframe UI SDK 与 ACP Harness 适配。

### MCP 网关（独立 Go 服务，可选）

- 统一登记远程 Streamable HTTP/SSE 或网关托管 stdio 的 MCP Server，向上提供工具发现与调用代理（`/v1/mcp/tools/list`、`/v1/mcp/tools/call`）。
- 凭据 AES-256-GCM 加密；支持 Server 级默认凭据、**工作区凭据覆盖**、**OAuth Client Credentials / RFC 8693 Token Exchange / OBO** 令牌换取与缓存。
- 治理：每 Server 限流（429）、连续失败熔断（503 + 半开探测）、后台健康探测；每次调用发布 SSE 实时流转事件，调用日志按 `runId`/`toolCallId` 过滤。
- 产物回调：网关收集产物并上传到 Plugento，登记为工作台可下载产物。
- 多实例：配置 `PLUGENTO_MCP_GATEWAY_REDIS_URL` 后配置/凭据/日志/限流/熔断/事件共享到 Redis。
- 管理端「MCP 网关」菜单经后端代理无感嵌入，支持查看工具、单工具试调用、工作区凭据、OAuth/OBO 配置、调用日志与实时流转图。
- 自带 Mock MCP Server（`mcp-gateway/cmd/plugento-mock-mcp`，8 个工具 + 模拟 OAuth 令牌端点），用于联调与演示。

### 模型路由网关（独立 Go 服务，可选）

- OpenAI 兼容数据面：`/v1/chat/completions`、`/v1/responses`、`/v1/models`。
- Provider 与多 Key 池（AES-256-GCM 加密）、模型别名/上下文窗口/路由优先级与权重、客户端虚拟 Key 与模型白名单。
- 首字节前失败自动切换 Key / 路由并冷却；请求日志、Token/缓存/TTFT 统计、上下文窗口分块计量与 SSE 实时流转图。
- 管理页（`@plugento/gateway-admin`）嵌入管理端「路由网关」，复用 HttpOnly Cookie 会话，经 `/api/v1/admin/gateway/**` 代理访问。

### 外部 Agent 运行底座（可选模块，默认关闭）

- 新建/编辑 Agent 时可选择运行底座：自建 NATIVE，或 Claude Code / Codex / Pi 外部底座。
- 外部底座经 ACP 协议在 Docker 云端沙箱中执行，使用统一镜像 `docker/agent-runtime/`（`plugento-agent-runtime:latest`）；支持权限档（`READ_ONLY` / `WORKSPACE_WRITE` / `FULL_AUTO`）与密钥环境变量加密保存。
- 工作台统一展示「外部」标签、流式文本与工具卡片；运行记录与审计同样可查。

### 定时任务

- 管理端按 Cron 表达式（UTC，6 段）创建定时触发器，到期以创建者身份向绑定会话发起 Run。
- `last_run_at` 原子 claim 防止多副本重复触发；Run 异步执行，终态回写 `lastRunAt` / `lastError`；关联会话不存在时自动停用任务。
- 相邻执行间隔不得快于调度轮询间隔（默认 15s，可配）。

### 运行追踪与审计

- **Agent 运行追踪**：独立 `trace_runs` / `trace_spans` / `trace_events`（Trace 连接池可独立库）；热路径 `TraceRecorder` 入队（Redis Streams 或内存队列）→ `TraceWorker` 批量写库；Redis Streams 周期 `XAUTOCLAIM` 接管 pending 消息（默认 30s）。
- **OTLP**：HTTP JSON / Protobuf 入口 `POST /v1/traces` 与 gRPC 4317；分级采样（默认 0.2，错误/Run 摘要/确认事件始终保留）；7/30/90 天分级清理。
- **运行详情**：步骤瀑布图、事件时间线、关联审计日志三 Tabs，与审计详情互链。
- **操作审计**：登录/失败/登出与所有写操作通过 `@AuditAction` 统一入 `audit_logs`；请求参数与 before/after 变更自动脱敏（密码、令牌、密钥等打码）；支持按关键字/动作/结果筛选与详情抽屉。
- **审计保留清理**：`PLUGENTO_AUDIT_LOG_RETENTION_DAYS`（默认 `0`=不清理）>0 时定时清理过期日志。
- **用量统计**：按模型调用记录 Prompt/Completion Tokens 与耗时汇总及明细。

### 管理、安全与前端

- 服务端不透明会话 + HttpOnly Cookie（`SameSite=Lax`、空闲超时/绝对有效期、登出即吊销）、同源 CSRF 校验、本地账号 BCrypt、工作区成员 `ADMIN` / `MEMBER` 角色隔离。
- 所有列表统一 `PageResult` + `PagedTable`（10/20/50、总数、跳页）；敏感字段用 `SecretBox`（由 `PLUGENTO_SECRET_KEY` 派生 AES-256-GCM），接口只回显 `hasApiKey` / `configuredSecrets`。
- 前端 `@plugento/ui` 基于 Ant Design 6 / Ant Design X 2 / ProComponents 3 的白蓝简约企业主题；业务应用只从 `@plugento/ui` 导入组件。

## 架构速览

```text
工作台 /admin/（React）                    工作台 /（React）
        │  HttpOnly Cookie                      │
        └────────────── nginx ──────────────────┘
                         │ /api /v1/traces /actuator
              ┌──────────▼──────────┐
              │   plugento-web      │  REST / SSE / 鉴权 / 静态托管
              ├─────────────────────┤
              │   plugento-kernel   │  微内核：14 槽位 · ToolGateway · Policy · Confirmation
              ├──────────┬──────────┤
              │ account  │ builtin-*│  Harness / MCP Host / OpenAI 兼容模型 / 本地存储
              └────┬─────┴────┬─────┘
       MySQL 8（业务）    Trace 存储（MySQL + Redis Streams）
       + 可选外部模块：plugento-external-agent（ACP + Docker 沙箱）
       + 可选 Go 服务：gateway（模型路由） / mcp-gateway（MCP 代理）
```

- 后端 12 个 Maven 模块：`plugento-common`、`plugento-kernel-api`（不依赖 Spring）、`plugento-kernel`、`plugento-account`、`plugento-builtin-*`（harness / mcp / llm / files）、`plugento-web`、`plugento-extension-sdk-java`、`plugento-external-agent`、`plugento-app`。
- 模块边界：跨模块只允许 import 对方 `.api.` 包（`plugento-app` 装配豁免）；`ModularityTest`、`ArchitectureGuardTest`、`ModuleRegistryTest` 守卫架构约束。
- 数据与接口细节见 [`spec/architecture/overview.md`](spec/architecture/overview.md)、[`spec/architecture/data-model.md`](spec/architecture/data-model.md)、[`spec/api/api.md`](spec/api/api.md)。

## 快速开始

### 前置要求

- JDK 25、Maven 3.9+
- MySQL 8（需要 Redis 可选：Trace Streams 与 MCP 网关共享状态使用）
- Python 3.12 + `openpyxl==3.1.5`（Excel 插件；`pip install openpyxl==3.1.5`）
- Node 20+ / pnpm（前端构建与开发）
- Go 1.26.2（仅构建可选网关时需要）
- Docker（仅外部 Agent 运行底座需要）

### 1. 构建后端与前端

```bash
git clone https://github.com/xiaou61/Plugento.git
cd Plugento

# 后端可执行 jar（产物：backend/plugento-app/target/plugento-app-0.0.1-rc.1.jar）
cd backend && mvn -B -DskipTests package && cd ..

# 前端（产物：frontend/apps/{web,admin,gateway}/dist）
cd frontend && pnpm install --frozen-lockfile && pnpm -r build && cd ..

# 可选：两个 Go 网关
cd gateway && go test ./... && go build -o plugento-gateway ./cmd/plugento-gateway && cd ..
cd mcp-gateway && go test ./... && go build -o plugento-mcp-gateway ./cmd/plugento-mcp-gateway && cd ..
```

### 2. 准备环境变量并启动

复制 [`.env.example`](.env.example) 为本地忽略文件，按需填写后导出到进程环境（**不要把真实凭据写入仓库**）：

```bash
export PLUGENTO_DB_URL='jdbc:mysql://<host>:3306/plugento?useSSL=false&allowPublicKeyRetrieval=true&connectionTimeZone=UTC&forceConnectionTimeZoneToSession=true&characterEncoding=utf8'
export PLUGENTO_DB_USER='<db-user>'
export PLUGENTO_DB_PASSWORD='<db-password>'
export PLUGENTO_AUTH_COOKIE_SECURE='false'
export PLUGENTO_SECRET_KEY='<随机长密钥：加密扩展配置与密钥>'

# 可选：默认模型（也可启动后在管理端「模型配置」添加）
export PLUGENTO_LLM_BASE_URL='https://<llm-host>/v1'
export PLUGENTO_LLM_MODEL='<model-name>'
export PLUGENTO_LLM_API_KEY='<llm-api-key>'

java -jar backend/plugento-app/target/plugento-app-0.0.1-rc.1.jar --spring.profiles.active=dev
```

- `dev` profile 会加载 `db/devdata` 的本地开发种子账号：`admin` / `plugento-dev`（**仅本地开发**）。
- 默认监听 `8080`（`PLUGENTO_PORT` 可改）；健康检查 `GET /actuator/health`。
- 启动时 Flyway 自动建表/迁移（`classpath:db/migration`）。

### 3. 启动前端（开发模式）

```bash
cd frontend
pnpm --filter @plugento/web dev      # 工作台 http://localhost:5173
pnpm --filter @plugento/admin dev    # 管理端 http://localhost:5174/admin/
```

Vite 已把 `/api` 代理到 `http://127.0.0.1:8080`。生产部署由 nginx 同源托管 `apps/web/dist`（`/`）与 `apps/admin/dist`（`/admin/`）并反代 `/api/`、`/v1/traces`。

### 4. 可选：启动两个 Go 网关与外部运行底座

- **模型路由网关**：见 [`gateway/README.md`](gateway/README.md)；启动后在 Plugento 环境变量设置 `PLUGENTO_GATEWAY_ENABLED=true`、`PLUGENTO_GATEWAY_URL=http://127.0.0.1:9000`、`PLUGENTO_GATEWAY_ADMIN_TOKEN=<内部 Token>`，管理端出现「路由网关」菜单。
- **MCP 网关**：见 [`mcp-gateway/README.md`](mcp-gateway/README.md)；设置 `PLUGENTO_MCP_GATEWAY_ENABLED=true`、`PLUGENTO_MCP_GATEWAY_URL=http://127.0.0.1:9100`、`PLUGENTO_MCP_GATEWAY_TOKEN=<内部 Token>` 与回调地址 `PLUGENTO_MCP_GATEWAY_CALLBACK_URL`，管理端出现「MCP 网关」菜单。联调可用内置 Mock MCP：`cd mcp-gateway && PLUGENTO_MOCK_MCP_ADDR=127.0.0.1:9200 go run ./cmd/plugento-mock-mcp`。
- **外部 Agent 运行底座**：构建沙箱镜像 `docker build -t plugento-agent-runtime:latest --build-arg NODE_IMAGE=node:22-bookworm-slim --build-arg NPM_REGISTRY=https://registry.npmjs.org docker/agent-runtime`，然后设置 `PLUGENTO_EXTERNAL_AGENTS_ENABLED=true`；管理端出现「运行底座」菜单，详见 [`docker/agent-runtime/README.md`](docker/agent-runtime/README.md)。

### 5. 使用流程（管理员 → 业务人员）

1. 管理员登录 `/admin/`：在「成员管理」添加业务员（`MEMBER`）；在「模型配置」添加 OpenAI 兼容模型（API Key 只写不回显）；按需在「插件管理」上传 zip 插件或「从 MCP 网关接入」；在「Agent 市场」用三步向导创建 Agent（图标、分类、运行底座、技能、可用插件、系统提示词）；在「定时任务」按需建 Cron 任务。
2. 业务人员登录 `/`：选择 Agent 新建会话 → 上传 Excel 等文件 → 发送自然语言任务 → 查看工具调用过程 → 在确认卡上同意/拒绝写操作 → 在右侧下载产物。
3. 管理员在「运行记录」「用量统计」「操作日志」查看步骤瀑布、事件、关联审计、Token 用量与脱敏后的操作详情；在「路由网关」「MCP 网关」查看实时流转与调用日志。

更多权限、接口、错误码与审计动作见 [`spec/api/api.md`](spec/api/api.md)、[`spec/frontend/ux.md`](spec/frontend/ux.md)。

## 开发与测试

```bash
# 后端测试（真实 MySQL 测试库；连接只放 backend/config/test-db.local.env，勿提交）
./scripts/test-db.sh mvn -B -pl plugento-app -am test

# 只跑受影响测试
./scripts/test-db.sh mvn -B -pl plugento-app -am test -Dtest=AdminApiIntegrationTest,ChatFlowIntegrationTest -Dsurefire.failIfNoSpecifiedTests=false

# 后端打包
cd backend && mvn -B -DskipTests package

# 前端类型检查 + 构建
cd frontend && pnpm -r build

# Go 网关
cd gateway && go test ./... && cd ../mcp-gateway && go test ./...

# SDK 检查
cd sdk/plugin-sdk-ts && node --test test/plugin.test.mjs
python -m py_compile sdk/plugin-sdk-python/plugento_sdk.py sdk/channel-sdk/channel_sdk.py plugins/excel/server.py plugins/text-tools/server.py

# 压测脚本（k6，仅隔离环境）
k6 run scripts/loadtest/k6-chat-flow.js -e BASE_URL=http://localhost:8080 -e LOADTEST_USERNAME='<user>' -e LOADTEST_PASSWORD='<password>'
```

- 测试库约定：本机 MySQL 不动，默认用服务器上的远程测试库 `plugento_test`（共享资源，同一时刻只跑一轮）；URL 指向本机时 `test-db.sh` 自动派生独占库并清理。详见 [`spec/operations/testing-and-delivery.md`](spec/operations/testing-and-delivery.md)。
- CI（[`.github/workflows/ci.yml`](.github/workflows/ci.yml)）：后端测试（MySQL 8 service）、模型路由网关 / MCP 网关 Go 测试、前端构建与 SDK 检查。
- 固定架构守卫：`ModularityTest`、`ArchitectureGuardTest`、`ModuleRegistryTest` 随测试自动运行。

## 项目结构

```text
backend/                   Java 25 + Spring Boot 4.1.1，Maven 12 模块
  plugento-common/         零依赖通用工具（JSON / 摘要 / 文本 / 错误 / 数字解析）
  plugento-kernel-api/     槽位契约、REST/SSE 模型与事件（不依赖 Spring）
  plugento-kernel/         微内核运行时（槽位、工具网关、策略、追踪、定时任务等）
  plugento-account/        账号 / 工作区 / 成员 / 会话认证
  plugento-builtin-*/      默认 Harness / MCP Host / OpenAI 兼容模型 / 本地存储
  plugento-web/            REST / SSE / 鉴权 / 内部回调 / 管理端代理
  plugento-extension-sdk-java/  Java 扩展 SDK
  plugento-external-agent/ 可选外部 Agent 模块（ACP + Docker 沙箱，默认关闭）
  plugento-app/            启动、Flyway、守卫测试、集成测试
frontend/                  pnpm workspace
  apps/web/                工作台（React 19 + @plugento/ui）
  apps/admin/              管理端（含 Agent/插件/槽位/运行/审计/定时任务）
  apps/gateway/            模型路由网关管理 UI（嵌入 Go 二进制）
  packages/core|ui|gateway-admin|plugin-ui  共享 API/SSE、组件库、网关管理、插件 UI 协议
gateway/                   独立 Go 模型路由网关（数据面 + 管理面 + 内嵌管理 UI）
mcp-gateway/               独立 Go MCP 网关（含 plugento-mock-mcp 联调服务）
plugins/                   工具插件：excel（对账）、text-tools（示例）、_template（模板）
sdk/                       Python / TypeScript / Java 插件 SDK、渠道 SDK、UI SDK、Harness 适配
docker/agent-runtime/      外部运行底座统一镜像（Claude Code / Codex / Pi ACP 包装）
docs/                      插件开发指南
spec/                      设计与规范真源（product / architecture / api / frontend / agents / extensions / operations / adr）
demo/rc1-walkthrough/      rc.1 演示副本（剧本、截图、PDF、旁白、实测记录）
scripts/                   测试辅助脚本 test-db.sh、压测脚本 loadtest/
```

## 文档与设计规范

- **[`spec/`](spec/README.md)** 是设计与规范真源：做了什么、为什么这样设计、契约是什么、哪些决策已拍板都在这里；目录分为 `product/`、`architecture/`（含图）、`api/`、`frontend/`、`agents/`、`extensions/`、`operations/` 与 [`adr/`](spec/adr/README.md)（ADR-0001 ～ ADR-0021）。
- 插件开发与接入：[`docs/plugin-development.md`](docs/plugin-development.md)。
- 协作约定（代码与 spec 同一提交更新、公开仓库脱敏红线、测试与部署约定）：[`AGENTS.md`](AGENTS.md)。
- 过程调研笔记保留在 [`.agent/notes/`](.agent/notes/) 与 [`.agent/topics/`](.agent/topics/)，最终结论沉淀到 `spec/`。

## 安全与公开仓库约定

- 本仓库为公开仓库：**任何被 Git 跟踪的文件都不得写入真实服务器地址/端口、账号、口令、Token、API Key、私钥或数据库/Redis 连接串**；只允许写环境变量名与占位符（见 [`.env.example`](.env.example) 与 [`spec/operations/security-and-config.md`](spec/operations/security-and-config.md)）。
- 扩展配置 secret、模型 API Key、外部底座密钥、MCP 上游凭据均使用 AES-256-GCM 加密保存，接口只回显配置状态、不回显明文；审计与日志自动脱敏。
- zip 插件与技能文件做路径规范化与大小校验；插件子进程环境变量默认只继承白名单（`PATH`/`HOME`/`TEMP` 等）+ 插件声明的配置。
- 生产部署请启用 HTTPS 并设置 `PLUGENTO_AUTH_COOKIE_SECURE=true`、强随机 `PLUGENTO_SECRET_KEY` 与网关内部 Token。

## 版本与路线图

- 当前版本：**`0.0.1-rc.1`**（2026-12-22 发布）。后续按 `0.0.1-rc.N` 迭代。
- 本版本已包含：微内核 + 14 槽位、多 Agent 与技能、插件全生命周期与卸载、MCP 网关（P0–P2 + Redis 共享状态 + Mock MCP）、模型路由网关、外部运行底座、定时任务、运行追踪与 OTLP、审计脱敏与保留清理、统一分页、白蓝企业 UI、CI 与 k6 压测脚本。
- 后续候选：Webhook 事件触发器、管理端 Trace 采样设置与多层 span 树、插件子进程环境变量白名单增强、上下文窗口按模型预算裁剪、前端 Playwright E2E、真实外部 ACP Agent 生产联调、跨工作区/远程插件市场与计费等。

## 贡献与许可

- 欢迎提交 Issue 与 Pull Request：请先阅读 [`AGENTS.md`](AGENTS.md) 与 [`spec/README.md`](spec/README.md)，涉及行为的改动请同步更新对应 `spec/` 文档与测试。
- 开源协议：[MIT License](LICENSE)。
