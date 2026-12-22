# 03 · API 规格

> 状态：Active · 版本：`0.0.1-rc.1` · 更新：2026-12-21
> 基础前缀：`/api/v1`（OTLP 例外：`POST /v1/traces` 与 gRPC 4317）

## 1. 通用约定

- **认证**：除公开端点（`POST /api/v1/auth/login`、`POST /api/v1/auth/logout`、`GET /api/v1/agent-icons/{fileName}`、`POST /v1/traces`、`POST /api/v1/triggers/webhook/{token}`）外，均需有效的 HttpOnly Cookie 会话 `plugento_session`（服务端 `auth_sessions` 哈希校验；可选兼容 Bearer 同一不透明会话令牌，非 JWT）。非 GET/HEAD 的 `/api/v1/**` 写请求校验 `Origin`/`Referer` 同源或 `Sec-Fetch-Site`（允许 `same-origin`/`none` 及 `plugento.web.allowed-origins` 开发源），跨站返回 403。
- **管理员路径**：`/api/v1/extensions/**`、`/api/v1/slots/**`、`/api/v1/llm-profiles/**`、`/api/v1/agent-profiles/**`、`/api/v1/members/**`、`/api/v1/admin/**`；非 ADMIN 返回 403。
- **统一分页**：查询参数 `page`（默认 1）、`size`（默认 10，最大 100）；响应：
  ```json
  { "items": [], "total": 0, "page": 1, "size": 10 }
  ```
- **错误格式**：`{ "error": "中文错误信息" }`；400 参数/业务校验，401 未登录/令牌无效，403 无权限，404 资源不存在。
- **审计**：带 `@AuditAction` 的写接口在请求结束后由 `AuditLogInterceptor` 写入 `audit_logs`，含脱敏 `request_json` 与服务层 before/after `changes_json`；登录/刷新/退出由 `AuthController` 手动记录。
- **SSE**：`GET /api/v1/runs/{runId}/events?afterSeq=0`，`text/event-stream`，事件 `event:<type>` + `data:<json>`，收到 `run.finished` 结束。事件类型：`run.started`、`message.delta`、`message.done`、`tool.started`、`tool.finished`、`confirmation.required`、`artifact.created`、`error`、`run.finished`。历史回放与实时事件由 `RunEventHub` 按 `seq` 顺序串行投递（同一订阅不会并发回调、重复或乱序，`run.finished` 发送完成后结束响应）。

## 2. 认证 `/api/v1/auth`

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/login` | 公开 | `{username,password}` → `{user,expiresInSeconds}` 并 `Set-Cookie: plugento_session=<随机不透明会话>; Path=/; HttpOnly; SameSite=Lax; Max-Age=<sessionMaxTtl>`（HTTPS 时可配 `Secure`）；响应体不含任何 Token；成功记 `auth.login`，失败记 `auth.login.failed`（`workspace_id=0`，密码脱敏） |
| POST | `/logout` | 公开 | 读取 Cookie 对应会话并吊销（`revoked_at`），返回 204 并 `Set-Cookie` 清除（`Max-Age=0`）；记 `auth.logout`（有效会话记录操作者） |
| GET | `/me` | 登录 | 当前用户 `UserView(id,username,displayName,role,workspaceId)`；登录态通过 Cookie 会话恢复 |

## 3. 工作台接口

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/v1/capabilities` | 登录 | `CapabilitiesView{capabilities:string[], modules:[{id,name,description,capabilities,adminMenus}]}`：已启用可选模块贡献的能力与模块清单，前端据此渲染菜单/入口 |
| GET | `/api/v1/agents` | 登录 | Agent 目录：`AgentCatalogItem[]`（`id,kind(NATIVE/EXTERNAL),runtimeKind,name,description,systemPrompt,modelProfileId,isDefault,enabled,icon,category,skillKeys,…`）；`runtimeKind=NATIVE` 的 Agent 为 `kind=NATIVE`，选择外部运行底座的 Agent 为 `kind=EXTERNAL` 且携带 `runtimeKind`（如 `claude-code`） |
| GET | `/api/v1/skills` | 登录 | 合并插件技能与已启用自定义技能（`SkillView(key,name,description)`） |
| POST | `/api/v1/sessions` | 登录 | `{title?, agentProfileId?}` → `SessionView(…,agentProfileId,agentKind)`；缺省用默认 Agent；若所选 Agent 的 `runtimeKind` 非 `NATIVE`，对应运行底座未启用/不存在返回 400；`agentKind` 记录运行时底座 kind |
| GET | `/api/v1/sessions?page=&size=` | 登录 | 当前用户会话分页 `PageResult<SessionView>`（按 updated_at desc） |
| GET | `/api/v1/sessions/{sessionId}` | 登录/所有者 | `SessionDetail(session, messages[])` |
| DELETE | `/api/v1/sessions/{sessionId}` | 登录/所有者 | 204 |
| POST | `/api/v1/sessions/{sessionId}/runs` | 登录/所有者 | `{content, attachmentIds[], skillKey?}` → `RunView`；审计 `run.start`（targetId=runId）。非 NATIVE 运行底座的 Agent 忽略 `skillKey`：附件复制到会话工作区，在 Docker 云端沙箱中运行对应底座的 ACP 会话 |
| GET | `/api/v1/runs/{runId}` | 登录/所有者 | Run 状态、tokens、错误、时间 |
| POST | `/api/v1/runs/{runId}/confirm` | 登录/所有者 | `{stepId, approve}` 幂等；审计 `run.confirm` |
| POST | `/api/v1/runs/{runId}/cancel` | 登录/所有者 | 取消运行；审计 `run.cancel` |
| GET | `/api/v1/runs/{runId}/events?afterSeq=` | 登录/所有者 | SSE 事件流 |
| POST | `/api/v1/files` | 登录 | multipart `file` 上传；审计 `file.upload`；返回 `FileView` |
| GET | `/api/v1/files/{fileId}/content` | 登录/所有者 | 下载文件内容 |

## 4. 管理端接口

### 4.1 扩展与槽位

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/extensions?page=&size=` | 扩展分页列表（`ExtensionView`，含 `serverRef` 接入形态与 `removable`）；`enabled` 修改审计 `extension.update` |
| POST | `/api/v1/extensions/gateway` | 从 MCP 网关目录生成插件接入包并安装：`{id,name,description?,serverRef,tools?,trustLevel?}`（`trustLevel` 仅 `community`/`verified`，默认 `community`；`tools` 空表示 `"*"`）；经网关校验 `serverRef`/白名单工具；审计 `extension.install` |
| PATCH | `/api/v1/extensions/{extensionId}` | `{enabled}` 启停 |
| POST | `/api/v1/extensions/install` | multipart zip（≤20MB）；审计 `extension.install`；归档版本；网关插件安装时校验 `serverRef` 与白名单工具 |
| DELETE | `/api/v1/extensions/{extensionId}` | 卸载非内置、管理端安装的插件：仅当其他 workspace 无该扩展安装记录时允许（否则 400）；删除本 workspace 的安装记录、配置与版本归档，注销工具并清理安装目录；同 id 的目录插件重新加载；审计 `extension.uninstall`；不删除网关中的 MCP Server；204 No Content |
| GET | `/api/v1/extensions/{extensionId}/config` | 配置 schema + 普通值回显 + `configuredSecrets`（secret 不回显） |
| PUT | `/api/v1/extensions/{extensionId}/config` | `{values:{key:value}}`；secret 留空保持；审计 `extension.config.update`；保存后重置插件连接使新 env 生效 |
| GET | `/api/v1/extensions/{extensionId}/logs?tail=200` | 运行状态/连接状态/lastError/stderr 环形日志（≤500 行） |
| GET | `/api/v1/extensions/{extensionId}/health` | 扩展健康状态 |
| GET | `/api/v1/extensions/{extensionId}/versions` | 版本历史 |
| POST | `/api/v1/extensions/{extensionId}/versions/{version}/rollback` | 回滚；审计 `extension.rollback` |
| GET | `/api/v1/slots` | 14 槽位列表：`slot,label,description,currentExtensionId,options[{extensionId,name}]` |
| PUT | `/api/v1/slots/{slot}/binding` | `{extensionId}` 切换绑定；审计 `slot.bind` |

### 4.2 模型、Agent、技能、成员

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST/PATCH/DELETE | `/api/v1/llm-profiles`（`/{id}`） | 模型 Profile CRUD；字段 `name/providerKind/baseUrl/model/contextWindow/apiKey/isDefault/enabled`，`contextWindow` 默认 128000、范围 1024~10000000（越界 400）；`apiKey` 加密、不回显；审计 `llm.create/update/delete` |
| POST | `/api/v1/llm-profiles/models` | `{baseUrl, apiKey}` → `string[]`：服务端请求 `{baseUrl}/models`（Bearer apiKey）解析 `data[].id` 并排序，供管理端「获取模型」弹窗选择；审计 `llm.models.fetch`（审计请求体中 apiKey 自动脱敏） |
| GET | `/api/v1/agent-profiles?page=&size=` | 工作区 Agent 分页 |
| GET | `/api/v1/agent-profiles/templates` | 5 个 Agent 模板（`AgentTemplate`） |
| POST | `/api/v1/agent-profiles/templates/{templateKey}/install` | 安装模板（重名报错）；审计 `agent.create` |
| POST/PATCH/DELETE | `/api/v1/agent-profiles`（`/{id}`） | Agent CRUD（icon/category/runtimeKind/skillKeys/pluginKeys/isDefault/enabled）；`runtimeKind` 默认 `NATIVE`，可填运行底座 key（需为已启用底座）；非 `NATIVE` 时 `systemPrompt` 可为空；`pluginKeys` 为可用插件 id 数组（`null` 兼容旧行为=全部已启用插件，`[]`=不授予插件工具，PATCH 不传=保持原值）；审计 `agent.create/update/delete` |
| POST | `/api/v1/agent-profiles/icon` | multipart 图标（PNG/JPG/WebP/GIF ≤1MB，magic 校验）→ `{url:"/api/v1/agent-icons/<uuid>.<ext>"}`；审计 `agent.icon.upload` |
| GET | `/api/v1/agent-icons/{fileName}` | 公开缓存读取图标（`Cache-Control` 1 年 + `nosniff`） |
| GET | `/api/v1/admin/skills?page=&size=` | 合并插件+自定义技能分页 |
| GET | `/api/v1/admin/skills/templates` | 5 个技能模板及 installed 状态 |
| POST | `/api/v1/admin/skills/templates/{key}/install` | 安装技能模板；审计 `skill.create` |
| POST/PATCH/DELETE | `/api/v1/admin/skills`（`/{id}`） | 自定义技能 CRUD；审计 `skill.create/update/delete` |
| GET | `/api/v1/members?page=&size=` | 成员分页 |
| POST | `/api/v1/members` | `{username,password(≥8),displayName,role}`；审计 `member.create` |
| DELETE | `/api/v1/members/{userId}` | 移除成员；审计 `member.delete` |

### 4.3 运行治理与日志

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/admin/runs?page=&size=&status=&sessionId=` | 运行记录分页 |
| GET | `/api/v1/admin/runs/{runId}/steps` | 步骤时间线（优先 Trace spans，兼容旧 `run_steps`） |
| GET | `/api/v1/admin/runs/{runId}/trace` | `RunTraceView{traceId,run,steps,events,auditLogs}` |
| GET | `/api/v1/admin/usage?page=&size=` | 用量明细分页 |
| GET | `/api/v1/admin/usage/summary` | `{requests,promptTokens,completionTokens,avgLatencyMs}` |
| GET | `/api/v1/admin/audit-logs?page=&size=&keyword=&action=&success=` | 操作日志分页（含 `workspace_id=0` 全局认证事件），keyword 模糊匹配操作人/描述/动作/路径/targetId |
| GET | `/api/v1/admin/webhook-triggers?page=&size=` | Webhook 事件触发器分页：`WebhookTriggerView{id,name,tokenPrefix,sessionId,prompt,enabled,createdBy,lastTriggeredAt,lastError,createdAt,updatedAt}` |
| POST | `/api/v1/admin/webhook-triggers` | 新建 Webhook 触发器 `{name,sessionId,prompt,enabled?}`；响应 `WebhookTriggerCreateResult{trigger, token}`，token 仅此一次返回（库内只存 SHA-256 哈希与 tokenPrefix）；审计 `webhook-trigger.create` |
| PATCH | `/api/v1/admin/webhook-triggers/{id}` | 修改 name/sessionId/prompt/enabled（均可选）；审计 `webhook-trigger.update` |
| DELETE | `/api/v1/admin/webhook-triggers/{id}` | 删除 Webhook 触发器；审计 `webhook-trigger.delete` |
| POST | `/api/v1/triggers/webhook/{token}` | 公开入口（无需登录）；token 校验通过且 enabled 则对绑定会话 `startRun`（body 作为 `[Webhook 事件]` JSON 附加到 prompt）；返回 `{runId,status}`；同一 token 两次触发间隔 < `PLUGENTO_WEBHOOK_TRIGGER_MIN_INTERVAL_SECONDS` 返回 429；无效/停用 404 |
| GET | `/api/v1/admin/scheduled-tasks?page=&size=` | 定时触发器分页：`ScheduledTaskView{id,sessionId,name,cronExpression,prompt,enabled,createdBy,lastRunAt,lastError,nextRunAt,createdAt,updatedAt}` |
| POST | `/api/v1/admin/scheduled-tasks` | 新建定时触发器 `{name,sessionId,cronExpression,prompt,enabled?}`（cron 为 Spring 6 段表达式，UTC；相邻执行间隔须 ≥ 调度轮询间隔；到期以创建者身份对该会话 `startRun`）；审计 `scheduled-task.create` |
| PATCH | `/api/v1/admin/scheduled-tasks/{id}` | 修改 name/sessionId/cronExpression/prompt/enabled（均可选）；审计 `scheduled-task.update` |
| DELETE | `/api/v1/admin/scheduled-tasks/{id}` | 删除定时触发器；审计 `scheduled-task.delete` |

### 4.4 外部 Agent（可选模块，默认关闭）

模块关闭时不注册 `PlatformModule`/`AgentExecutionPort`/`AgentCatalogContributor`，能力清单不含 `external-agents`，`/api/v1/admin/external-agents/**` 统一返回 404，管理端不显示「外部 Agent」菜单，`/api/v1/agents` 仅返回自建 Agent。前端由 `GET /api/v1/capabilities` 驱动，不再探测 404。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/admin/external-agents/status` | `{enabled:true, sandboxModes:["LOCAL","DOCKER"], permissionModes, defaultSandboxMode, dockerNetwork}` |
| GET | `/api/v1/admin/external-agents/templates` | 3 个连接器模板：`claude-code`、`codex`、`pi`（含默认 ACP 启动命令） |
| POST | `/api/v1/admin/external-agents/templates/{templateKey}/install` | 安装模板（同 Key 报错；默认未启用）；审计 `external.install` |
| GET | `/api/v1/admin/external-agents?page=&size=` | 连接器分页；`secretEnv` 不回显，仅返回 `secretKeys` |
| POST | `/api/v1/admin/external-agents` | 新增连接器 `{runtimeKey,name,icon,category,description,protocol,command[],sandboxMode,sandboxImage,permissionMode,env,secretEnv,enabled}`；审计 `external.create` |
| PATCH | `/api/v1/admin/external-agents/{id}` | 修改连接器（`secretEnv` 非空项合并更新，空值保持原密钥）；启用 DOCKER 时必须配置 `sandboxImage`；审计 `external.update` |
| DELETE | `/api/v1/admin/external-agents/{id}` | 删除连接器；审计 `external.delete` |

## 5. 网关 API（独立 Go 服务 `gateway/` 与 `mcp-gateway/`）

Go 网关数据面 `/v1/*` 对外提供模型调用；管理 API `/admin/api/*` 只在内网监听（默认 `127.0.0.1:9000`），由 Plugento 管理端通过后端无感代理访问（见 5.3）；独立管理页 `apps/gateway` 仅作开发/可选入口，生产环境 8042 反代只暴露 `/v1/*` 与 `/healthz`。部署说明见 [gateway/README.md](../../gateway/README.md)。

### 5.1 数据面（OpenAI 兼容）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | `{status:"ok", time}` |
| GET | `/v1/models` | `{object:"list", data:[{id: 模型别名, object:"model", created, owned_by:"plugento-gateway"}]}`；`PLUGENTO_GATEWAY_REQUIRE_CLIENT_KEY=true` 时需 `Authorization: Bearer sk-plg-...` |
| POST | `/v1/chat/completions` | 请求体透传并把 `model` 替换为选中的上游模型；流式 SSE 原样透传并解析 usage（兼容 `prompt_tokens/completion_tokens/prompt_cache_hit_tokens/prompt_tokens_details.cached_tokens`）；响应头附 `X-Plugento-Request-Id`、`X-Plugento-Provider` |
| POST | `/v1/responses` | 同上，转发到上游 `{baseUrl}/responses`，解析 `input_tokens/output_tokens/input_tokens_details.cached_tokens` 与 `response.output_text.delta` |

- 错误统一 `{"error":{"message":"...","type":"..."}}`；模型未配置 404 `model_not_found`；客户端 Key 不允许该模型 403 `permission_error`；全部上游失败 502/503 `gateway_error`。
- 处理顺序：解析 body/model → 校验客户端 Key 与允许模型 → 按模型别名查内存路由快照 → 按 `priority` 升序尝试路由，同 Provider 内按 `weight` 轮询 Key；首字节写出前遇到可重试上游状态（401/403/404/408/429/5xx）、超时或网络错误则切换 Key/下一条路由，并把失败 Key 置入冷却（401/403 600s、429 取 `Retry-After` 或 30s 上限 300s、其他 15s）；成功后清空冷却。
- 非流式响应在响应体解析 usage；流式在转发过程中解析 SSE `data:` 中的 usage 与文本增量；上游未返回 usage 时 `promptTokens` 用上下文字符估算、`completionTokens` 用文本估算。

### 5.2 管理 API（`Authorization: Bearer <PLUGENTO_GATEWAY_ADMIN_TOKEN>`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/admin/api/overview` | `{stats, active, providers, models, clientKeys, recentRequests}` |
| GET | `/admin/api/stream` | SSE 实时事件流（`data:` 为 `{type, ts, data}`）：`request.started`、`route.decided`、`upstream.first_token`、`request.completed`、`request.failed`；附带最近 80 条环形缓冲与 15s 心跳 |
| GET/POST | `/admin/api/providers` | Provider 列表（含 keys）/ 新增 `{name,kind,baseUrl,timeoutSeconds,enabled}`（baseUrl 需 http/https） |
| PATCH/DELETE | `/admin/api/providers/{id}` | 修改 / 删除 Provider（级联删除 Key 与路由） |
| POST | `/admin/api/providers/{id}/keys` | 新增上游 Key `{name,apiKey,weight,enabled}`；`apiKey` 加密存储，响应只含 `keyPrefix` |
| PATCH/DELETE | `/admin/api/keys/{id}` | 修改 Key（`apiKey` 留空保持原值，填写则替换并清除冷却）/ 删除 |
| GET/POST | `/admin/api/models` | 模型路由列表 / 新增 `{alias,contextWindow(1024~10000000),enabled,routes:[{providerId,upstreamModel,priority,weight,enabled}]}` |
| PATCH/DELETE | `/admin/api/models/{id}` | 修改模型路由（`routes` 缺省保持原路由）/ 删除 |
| GET/POST | `/admin/api/client-keys` | 客户端 Key 列表 / 签发 `{name,allowedModels,enabled}`；POST 响应额外返回一次明文 `key`（`sk-plg-...`） |
| PATCH/DELETE | `/admin/api/client-keys/{id}` | 修改名称/允许模型/启用状态（不可改明文 Key）/ 删除 |
| GET | `/admin/api/requests?page=&size=&status=&model=` | 请求日志分页（`{items,total,page,size}`，默认 1/10，size ≤100） |
| GET | `/admin/api/requests/{id}` | 请求详情（含 `breakdown` 上下文分块与 `routeTrace` 路由轨迹） |

### 5.3 Plugento 管理端无感代理（`/api/v1/admin/gateway/**`）

浏览器只携带 Plugento 管理端 HttpOnly Cookie 会话访问 `/api/v1/admin/gateway/**`（`AuthFilter` 校验 `ADMIN` 角色，等同其他 `/api/v1/admin/**`）；`GatewayAdminProxyController` 在后端注入内部 `PLUGENTO_GATEWAY_ADMIN_TOKEN` 后转发到内网 Go 网关 `/admin/api/**`，浏览器不接触网关管理 Token，也没有 OAuth 或第二个登录页。需配置 `plugento.gateway.enabled=true`（对应环境变量 `PLUGENTO_GATEWAY_ENABLED`、`PLUGENTO_GATEWAY_URL`、`PLUGENTO_GATEWAY_ADMIN_TOKEN`）；关闭时代理不注册（404）、能力清单不含 `model-gateway`、管理端不显示「路由网关」菜单。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/admin/gateway/{overview,providers,models,client-keys,requests,requests/{id}}` 等 | 透传 GET 到网关管理 API（白名单路径：`overview / stream / providers* / keys/* / models* / client-keys* / requests*`） |
| GET | `/api/v1/admin/gateway/stream` | SSE 透传网关实时事件流（`text/event-stream`，关闭缓冲，逐块 flush） |
| POST/PATCH/DELETE | `/api/v1/admin/gateway/**` | 透传到网关管理 API 写接口；审计动作 `gateway.config`（请求体中 `apiKey` 由 `WebAuditSupport` 脱敏） |

- 网关不可达时返回 502 `{"error":"模型路由网关暂不可用"}`；未知子路径返回 404。

### 5.4 MCP 网关（独立 Go 服务 `mcp-gateway/`，P0 / P1）

数据面与管理 API 均要求 `Authorization: Bearer <PLUGENTO_MCP_GATEWAY_TOKEN>`（未配置 Token 时仅开发模式放行并告警）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 `{"status":"ok"}` |
| POST | `/v1/mcp/tools/list` | `{workspaceId, serverRef, userId?, userToken?}` → `{serverRef, tools:[{name,description,inputSchema,readOnly,destructive}]}`；实时连接（或拉起 stdio 进程）拉取并刷新缓存；`workspaceId` 用于选择工作区凭据覆盖，`userId/userToken` 用于 OAuth/OBO 令牌换取 |
| POST | `/v1/mcp/tools/call` | `{workspaceId, sessionId, runId, toolCallId, serverRef, tool, arguments, userId?, userToken?}` → `{content, structuredContent?, artifacts:[{file,name}], isError}`；工具/上游/产物回调错误返回 200 + `isError:true`，鉴权/参数错误 4xx，未知 server 404，停用 server 的 list 409 / call 返回 200 `isError:true`；限流返回 429（`error` 字段），熔断打开返回 503（`error` 字段） |
| GET | `/admin/api/overview` | Server 数量、启用数、调用总数、活跃调用 `activeCalls`（Redis 模式下为所有实例共享）与最近 10 条调用 |
| GET/POST | `/admin/api/servers` | MCP Server 列表 / 登记（输入 `ref/name/transport/url/headers/secretHeaders/command/cwd/env/secretEnv/timeoutSeconds/enabled`；secret 只写不回显，返回 `secretHeaderKeys/secretEnvKeys`；视图含 `circuitOpen`/`circuitFailures`/`oauthConfigured`/`oauthFlow`） |
| GET/PATCH/DELETE | `/admin/api/servers/{ref}` | 查看 / 修改 / 删除 Server（PATCH 不传 secret 保持原值，传 `{}` 清空） |
| POST | `/admin/api/servers/{ref}/refresh` | 实时拉取 `tools/list` 并更新缓存与 `lastError` |
| GET | `/admin/api/servers/{ref}/tools` | 缓存工具、`toolsFetchedAt`、`lastError` |
| POST | `/admin/api/servers/{ref}/tools/call` | 管理端试调用单个工具：`{tool, arguments?, workspaceId?, runId?, sessionId?, toolCallId?, userId?, userToken?}` → 同数据面 `tools/call` 响应；与数据面共用限流/熔断/工作区凭据/OAuth/产物回调/调用日志/SSE 事件；省略 `arguments` 按 `{}` 处理；经 Plugento 代理的写方法审计 `mcp-gateway.config` |
| GET/PUT/DELETE | `/admin/api/servers/{ref}/credentials` | 工作区凭据覆盖（`workspaceId` 查询参数或 PUT body）：GET 返回 `{workspaceId,configured,secretHeaderKeys,secretEnvKeys}`；PUT `{workspaceId,secretHeaders?,secretEnv?}` 合并保存（留空字段保持）；DELETE 清除；变更后丢弃该 Server 客户端缓存 |
| GET/PUT/DELETE | `/admin/api/servers/{ref}/oauth` | 上游 OAuth/OBO 配置（仅 HTTP 传输）：GET `{configured,flow,tokenUrl,clientId,scope,audience,userIdParam,hasClientSecret}`；PUT `{flow(客户端凭据/token_exchange/obo),tokenUrl,clientId,clientSecret?,scope?,audience?,userIdParam?}`（secret 留空保持、不回显）；DELETE 清除；变更后丢弃客户端缓存并清空令牌缓存 |
| GET | `/admin/api/calls?page=&size=&serverRef=&status=&runId=&toolCallId=` | 调用日志分页（`PageResult` 形状 `{items,total,page,size}`；支持按 serverRef / status / runId / toolCallId 过滤，用于与 Plugento Trace 对齐） |
| GET | `/admin/api/calls/{id}` | 单条调用日志 |
| GET | `/admin/api/stream` | SSE 实时事件流（`data:` 为 `{type, ts, data}`）：`call.started`、`call.completed`、`call.failed`；事件带 `id/serverRef/serverName/toolName/workspaceId/runId/toolCallId`，附最近 80 条环形缓冲与 15s 心跳 |

Plugento 管理端无感代理（`/api/v1/admin/mcp-gateway/**`）：`AuthFilter` 校验 ADMIN Cookie 会话，`McpGatewayAdminProxyController` 注入内部 `PLUGENTO_MCP_GATEWAY_TOKEN` 转发到网关 `/admin/api/**`；白名单路径 `overview / stream / servers* / calls*`（含 `servers/{ref}/credentials`，`stream` 为 SSE 逐块透传）；写方法（POST/PUT/PATCH/DELETE）审计 `mcp-gateway.config`；超时 180s。需 `plugento.mcp-gateway.enabled=true`（`PLUGENTO_MCP_GATEWAY_ENABLED`、`PLUGENTO_MCP_GATEWAY_URL`、`PLUGENTO_MCP_GATEWAY_TOKEN`）；关闭时代理 404、能力清单不含 `mcp-gateway`、管理端不显示「MCP 网关」菜单；网关不可达 502。

Plugento 内部产物回调（P1，需 `plugento.mcp-gateway.enabled=true`）：`POST /api/v1/internal/mcp-gateway/artifacts`（`multipart/form-data`，字段 `workspaceId/sessionId/runId/toolCallId/serverRef/tool/name/contentType/file`，`Authorization: Bearer <PLUGENTO_MCP_GATEWAY_TOKEN>`；`AuthFilter` 放行该路径并排除 Cookie 会话）→ `{file, name}`。校验 Token、Run 归属（`workspaceId`，`sessionId` 需与 Run 一致）与大小上限 `plugento.mcp-gateway.max-artifact-mb`（默认 20MB，multipart 单文件上限 25MB），写入 `artifacts/gateway-<runId>/<uuid>__<name>` 暂存区，由 `ArtifactCollector` 登记 `files(ARTIFACT)` 后清理；审计 `mcp-gateway.artifact`。

## 6. OTLP 接入（对外）

| 协议 | 路径/端口 | Content-Type | 鉴权 |
| --- | --- | --- | --- |
| OTLP/HTTP JSON | `POST /v1/traces` | `application/json` | `Authorization: Bearer <key>` 或 `x-api-key: <key>`（`PLUGENTO_TRACE_OTLP_API_KEY`） |
| OTLP/HTTP Protobuf | `POST /v1/traces` | `application/x-protobuf` | 同上 |
| OTLP/gRPC | `TraceService.export`，端口 `PLUGENTO_TRACE_OTLP_GRPC_PORT`（默认 4317，0 关闭） | Protobuf | gRPC metadata `authorization` / `x-api-key` |

- 映射：`resourceSpans/scopeSpans/spans`（JSON）或 `ExportTraceServiceRequest`（Protobuf）→ `TraceRecorder.Span`，type=`OTLP_SPAN`；
- 属性：`gen_ai.tool.name` → `tool_name`；`gen_ai.request.model` → `model`；`gen_ai.usage.input_tokens|prompt_tokens` / `output_tokens|completion_tokens`；`plugento.workspace_id`（默认配置）、`plugento.run_id`、`plugento.session_id`；
- 鉴权失败返回 HTTP 401 / gRPC `UNAUTHENTICATED`；无 API Key 配置时默认不鉴权（生产必须配置）；
- 响应：JSON `{}`；Protobuf 空 `ExportTraceServiceResponse`。

## 7. 审计动作清单

`auth.login`、`auth.login.failed`、`auth.logout`、`extension.update`、`extension.install`、`extension.config.update`、`extension.rollback`、`extension.uninstall`、`slot.bind`、`llm.create`、`llm.update`、`llm.delete`、`llm.models.fetch`、`agent.create`、`agent.update`、`agent.delete`、`agent.icon.upload`、`member.create`、`member.delete`、`session.create`、`session.delete`、`run.start`、`run.confirm`、`run.cancel`、`file.upload`、`skill.create`、`skill.update`、`skill.delete`、`external.install`、`external.create`、`external.update`、`external.delete`、`gateway.config`、`mcp-gateway.config`、`mcp-gateway.artifact`、`webhook-trigger.create`、`webhook-trigger.update`、`webhook-trigger.delete`、`webhook-trigger.fire`、`scheduled-task.create`、`scheduled-task.update`、`scheduled-task.delete`。

## 8. 错误与审计注意点

- 不记录请求体中的密码/令牌/密钥：`AuditRequestCachingFilter` 仅缓存 JSON（64KB 上限），`WebAuditSupport` 对敏感键统一替换 `******`（字符串截断 400、整体 JSON 截断 4000）。
- 审计写入失败只打 warn，不影响业务请求；创建类接口可通过请求属性 `plugento.audit.targetId` 指定目标 ID（`run.start` 已使用）。
- OTLP 端点 `/v1/traces` 与 `/api/v1/**` 的认证机制独立；生产通过 nginx 将 `/v1/traces` 反代到后端。
- 外部 Agent 的 `secretEnv` 在审计请求体中被 `WebAuditSupport` 脱敏，响应只含 `secretKeys`；`command`/`env` 属于管理员配置的可信运行参数。
