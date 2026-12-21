# Plugento MCP Gateway

独立的 Go MCP 网关（可选服务，不侵入 Plugento Java 内核）：统一登记 MCP Server（远程 Streamable HTTP/SSE 或网关托管 stdio 子进程），对 Plugento 提供工具发现与调用代理、上游凭据加密保管/注入、调用日志与产物上传回调。

> 当前 P0 网关、P1 插件接入包、P2 治理/实时流转/workspace 凭据/OAuth-OBO 与 Redis 多实例共享状态均已实现，详见 [`spec/extensions/mcp-gateway-plugin-spec.md`](../spec/extensions/mcp-gateway-plugin-spec.md)。

## 目录

```
mcp-gateway/
  cmd/plugento-mcp-gateway/     入口（/v1/mcp 数据面 + /admin/api 管理面）
  internal/config/              环境变量配置
  internal/crypto/              AES-256-GCM 凭据加密
  internal/domain/              Server / Tool / CallLog 类型
  internal/mcp/                 stdio 子进程托管与 Streamable HTTP MCP 客户端
  internal/hub/                 实时事件环形缓冲与订阅者分发
  internal/store/               SQLite（单实例）或 Redis（多实例共享）存储
  internal/gateway/             HTTP 路由、管理 API、数据面代理、产物回调、限流/熔断/OAuth
```

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PLUGENTO_MCP_GATEWAY_ADDR` | `:9100` | 监听地址；管理 API 只应监听回环/内网 |
| `PLUGENTO_MCP_GATEWAY_DATA_DIR` | `./data` | 数据目录（`mcp-gateway.db` 与 `artifacts/`） |
| `PLUGENTO_MCP_GATEWAY_SECRET_KEY` | 开发默认（生产必须设置） | `secretHeaders` / `secretEnv` 的 AES-256-GCM 加密密钥 |
| `PLUGENTO_MCP_GATEWAY_TOKEN` | 空（数据面/管理 API 无鉴权，告警） | 内部服务 Token：Plugento 调用 `/v1/mcp/*` 与 `/admin/api/*` 时以 `Authorization: Bearer` 携带 |
| `PLUGENTO_MCP_GATEWAY_CALLBACK_URL` | 空 | Plugento 产物上传回调地址（如 `http://127.0.0.1:18095/api/v1/internal/mcp-gateway/artifacts`）；未配置时含产物的工具调用会失败 |
| `PLUGENTO_MCP_GATEWAY_CALLBACK_TOKEN` | 回退到 `PLUGENTO_MCP_GATEWAY_TOKEN` | 回调请求的 `Authorization: Bearer` Token，与 Plugento 侧一致 |
| `PLUGENTO_MCP_GATEWAY_MAX_ARTIFACT_MB` | `20` | 单产物大小上限（MB） |
| `PLUGENTO_MCP_GATEWAY_IDLE_SECONDS` | `600` | 托管 stdio 进程空闲回收秒数 |
| `PLUGENTO_MCP_GATEWAY_REQUEST_TIMEOUT_SECONDS` | `120` | 单次工具请求的全局超时上限（与 Server 自身 `timeoutSeconds` 取较小值） |
| `PLUGENTO_MCP_GATEWAY_RATE_LIMIT_PER_MINUTE` | `120` | 每 Server 每分钟 `tools/call` 上限（固定窗口）；`0` 关闭，超限返回 HTTP 429 |
| `PLUGENTO_MCP_GATEWAY_CIRCUIT_FAILURE_THRESHOLD` | `5` | 连续传输/协议失败阈值，达到后熔断该 Server；`0` 关闭 |
| `PLUGENTO_MCP_GATEWAY_CIRCUIT_COOLDOWN_SECONDS` | `30` | 熔断冷却秒数，到期后半开探测一次 |
| `PLUGENTO_MCP_GATEWAY_HEALTH_INTERVAL_SECONDS` | `60` | 后台健康探测间隔（刷新工具清单/lastError 并参与熔断）；`0` 关闭 |
| `PLUGENTO_MCP_GATEWAY_REDIS_URL` | 空 | 非空启用 Redis 共享状态（`redis://[:password]@host:6379/0`）：配置/凭据/OAuth/调用日志、实时事件（Pub/Sub）、限流/熔断、OAuth 令牌缓存与 `activeCalls` 在实例间共享；留空使用本地 SQLite + 进程内状态（单实例） |
| `PLUGENTO_MCP_GATEWAY_REDIS_PREFIX` | `mgw:` | Redis key 与 Pub/Sub 频道前缀（多套网关共用同一 Redis 时用于隔离） |

## 数据面（内部调用，需 Bearer Token）

- `POST /v1/mcp/tools/list`：`{workspaceId, serverRef}` → `{serverRef, tools:[{name,description,inputSchema,readOnly,destructive}]}`，实时拉取并刷新工具缓存。
- `POST /v1/mcp/tools/call`：`{workspaceId, sessionId, runId, toolCallId, serverRef, tool, arguments}` → `{content, structuredContent?, artifacts:[{file,name}], isError}`；工具业务错误以 200 + `isError=true` 返回，鉴权/参数/未知 server 返回 4xx。
- `GET /healthz`。

## 管理 API（`/admin/api`，需 Bearer Token）

| 接口 | 说明 |
| --- | --- |
| `GET /admin/api/overview` | Server 数量、启用数、调用总数与最近 10 条调用 |
| `GET/POST /admin/api/servers` | MCP Server 列表与登记 |
| `GET/PATCH/DELETE /admin/api/servers/{ref}` | 单个 Server 查看、修改、删除 |
| `POST /admin/api/servers/{ref}/refresh` | 实时连接（或拉起 stdio 进程）拉取 `tools/list` 并更新缓存 |
| `GET /admin/api/servers/{ref}/tools` | 查看缓存工具、最近错误与检查时间 |
| `POST /admin/api/servers/{ref}/tools/call` | 管理端试调用工具：`{tool, arguments?, workspaceId?, runId?, sessionId?, toolCallId?, userId?, userToken?}`，与数据面共用限流/熔断/凭据/OAuth/日志/SSE 事件 |
| `GET /admin/api/calls?page=&size=&serverRef=&status=&runId=&toolCallId=` | 调用日志分页（支持按 serverRef / status / runId / toolCallId 过滤） |
| `GET /admin/api/calls/{id}` | 单条调用日志 |

Server 输入字段：`ref`（`^[a-z0-9][a-z0-9-]*$`）、`name`、`transport`（`http` / `stdio`）、`url`、`headers`、`secretHeaders`、`command[]`、`cwd`、`env`、`secretEnv`、`timeoutSeconds`、`enabled`。`secretHeaders` / `secretEnv` 只写不回显（返回 `secretHeaderKeys` / `secretEnvKeys`），PATCH 时不传表示保持原值、传 `{}` 表示清空。

## 运行时行为

- **远程 HTTP**：Streamable HTTP 客户端，支持 JSON 与 SSE 响应、`Mcp-Session-Id` 会话头与 `MCP-Protocol-Version`；`secretHeaders` 注入请求头。
- **网关托管 stdio**：按需拉起并在调用间复用，空闲 `IDLE_SECONDS` 回收；独立工作目录（相对路径相对数据目录解析）+ 环境变量白名单（`PATH/HOME/LANG/TEMP/TMP/SYSTEMROOT/SYSTEMDRIVE/USERPROFILE/COMSPEC/WINDIR` + 声明的 `env`/`secretEnv` + `PLUGENTO_ARTIFACT_DIR`）；stderr 保留最近 500 行环形日志；请求超时会结束进程并在下次调用重启。
- **产物回调**：工具结果 `structuredContent.artifacts[{file|dataBase64, name, contentType}]` 由网关收集（stdio 从受托管的产物目录读取文件，远程 HTTP 用 `dataBase64`），在返回前调用 `CALLBACK_URL` multipart 上传（字段 `workspaceId/sessionId/runId/toolCallId/serverRef/tool/name/contentType/file`），回调返回 `{file,name}` 写入结果并清理临时文件；回调未配置或失败时该次调用 `isError=true`。
- 调用日志只记录元数据、耗时、错误与产物名称，不保存完整请求/响应正文；管理 API 与 {id} 详情支持 `runId` / `toolCallId` 过滤用于与 Plugento Trace 对齐。
- 工作区凭据覆盖：表 `mcp_server_workspace_credentials`（`server_id + workspace_id` 唯一）保存 `secretHeaders`/`secretEnv` 密文；数据面 `tools/list`/`tools/call` 按请求的 `workspaceId` 选择客户端（存在覆盖时按 `(server, workspace)` 独立缓存 HTTP 头或 stdio 进程，覆盖 key 优先于 Server 级默认凭据）；未配置覆盖的工作区回退 Server 级凭据；管理端 MCP 网关卡片提供「工作区凭据」弹窗。
- OAuth / OBO 令牌换取（仅 HTTP 传输）：表 `mcp_server_oauth` 保存 `flow/tokenUrl/clientId/clientSecret(密文)/scope/audience/userIdParam`；换取到的令牌以 `Authorization: Bearer` 注入上游请求并按 `(server, flow, userId, userToken 摘要)` 缓存到过期前 15s。
  - `client_credentials`：POST Token 端点 `grant_type=client_credentials` + `client_id/client_secret/scope/audience`。
  - `token_exchange`：RFC 8693 `grant_type=urn:ietf:params:oauth:grant-type:token-exchange`，要求数据面传入 `userToken`（`subject_token`），缺失时返回明确错误。
  - `obo`：数据面带 `userToken` 时走 token_exchange；否则走 `client_credentials` 并附加 `userIdParam=<userId>`（如 `requested_subject` / `login_hint`，用于支持主体参数的 IdP）。
  - 数据面 `tools/list`/`tools/call` 可携带 `userId` 与 `userToken`（Plugento 调用时透传 Run 所属 `userId`；管理端 MCP 网关卡片提供「OAuth/OBO」配置弹窗，卡片显示 `OAuth · flow` 标签）。
- 治理：每 Server 固定窗口限流（默认 120 次/分钟，超限 429 + `error` 字段）；传输/协议错误连续达到阈值后熔断（默认 5 次 / 冷却 30s，半开探测成功后恢复，管理页显示「熔断中」标签，ServerView 返回 `circuitOpen`/`circuitFailures`）；后台按 `HEALTH_INTERVAL_SECONDS` 探测启用 Server 刷新工具与 `lastError`（`0` 关闭）。
- 实时事件：每次 `tools/call` 发布 `call.started` / `call.completed` / `call.failed` 到内存 Hub，管理端经 `/admin/api/stream` 消费；`overview` 返回 `activeCalls`。配置 Redis 后事件同时经 Pub/Sub 广播到所有实例（按实例 ID 去重，订阅者可收到任意实例触发的事件；80 条回放缓冲仍为各实例本地）。
- Redis 共享状态（多实例，`PLUGENTO_MCP_GATEWAY_REDIS_URL` 非空时启用）：
  - 存储：Server 配置、workspace 凭据、OAuth 配置与调用日志改存 Redis（密文仍由 `PLUGENTO_MCP_GATEWAY_SECRET_KEY` 加密，key 前缀 `PLUGENTO_MCP_GATEWAY_REDIS_PREFIX`）；不再写本地 SQLite。
  - 治理状态：限流用 `INCR + PEXPIRE` 固定窗口计数；熔断用共享 Hash（Lua 脚本基于 Redis `TIME` 原子判定打开/半开/成功清零）；`activeCalls` 用 ZSET 记录进行中的 callId，读取时惰性清理超过请求超时上限的残留（实例崩溃遗留）。
  - OAuth 令牌缓存存 Redis（TTL = `expires_in - 15s`）。
  - 缓存失效：管理端修改/删除 Server、workspace 凭据或 OAuth 配置时，经 Redis `control` 频道广播，其他实例立即丢弃对应缓存客户端（stdio 进程按实例各托管一份）并清理 OAuth 令牌缓存。
  - Redis 故障时：限流/熔断查询按放行处理并记录日志；配置与日志读写返回错误，不会静默退回本地 SQLite。

## Mock MCP Server（联调/演示）

`cmd/plugento-mock-mcp` 是内置的 Mock MCP Server（Streamable HTTP + 模拟 OAuth 令牌端点），用于验证工具发现/调用、SSE 流转、限流熔断、工作区凭据/OAuth 注入与产物回调。

- 启动：`PLUGENTO_MOCK_MCP_ADDR=127.0.0.1:9200 go run ./cmd/plugento-mock-mcp`（默认监听 `127.0.0.1:9200`）。
- 端点：`POST /mcp`（MCP 协议）、`POST /oauth/token`（模拟 OAuth 令牌端点）、`GET /healthz`。
- 工具：

| 工具 | 类型 | 说明 |
| --- | --- | --- |
| `echo` | 只读 | 回显 `text` |
| `get_time` | 只读 | 返回当前 UTC / Unix 毫秒 / 本地时间 |
| `whoami` | 只读 | 返回请求携带的 `Authorization` 与请求头（验证静态密钥、工作区覆盖、OAuth/OBO 令牌） |
| `add` | 只读 | 计算 `a + b` |
| `slow` | 只读 | 等待 `seconds`（最大 30）后返回，用于实时流转 / activeCalls / 超时 |
| `fail` | 写操作 | 返回 `isError=true` 业务失败（不计入熔断） |
| `error` | 写操作 | 返回 JSON-RPC 错误，连续失败可触发熔断 |
| `make_artifact` | 写操作 | 通过 `structuredContent.artifacts[].dataBase64` 生成文本产物（需真实 Run 上下文经网关回调上传） |

- 模拟 OAuth（`POST /oauth/token`，表单编码，要求 `client_id`）：`grant_type=client_credentials` 返回 `mock-cc`（带用户参数如 `requested_subject=42` 时返回 `mock-cc-42`）；`grant_type=urn:ietf:params:oauth:grant-type:token-exchange` 返回 `mock-ex-<subject_token 摘要>`。
- 在网关登记：Server URL 填 `http://127.0.0.1:9200/mcp`。测试 OAuth/OBO 时 Token URL 填 `http://127.0.0.1:9200/oauth/token`、Client ID 任意非空（如 `mock-client`）、OBO 用户 ID 参数填 `requested_subject`，再在管理端「查看工具」里试调用 `whoami` 观察注入的 `Authorization`。

## 构建与测试

```powershell
# Go 1.26+（本机 scoop 安装的 go shim 在非交互 shell 可能不可用，可直接调用 go.exe）
cd mcp-gateway
go test ./...   # Redis 集成测试：MCP_GATEWAY_TEST_REDIS_URL 指向测试 Redis；未设置时自动尝试本机 redis-server，找不到则跳过
go vet ./...
go build -o dist/plugento-mcp-gateway.exe ./cmd/plugento-mcp-gateway
go build -o dist/plugento-mock-mcp.exe ./cmd/plugento-mock-mcp
```

Linux 交叉编译：`GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/plugento-mcp-gateway-linux-amd64 ./cmd/plugento-mcp-gateway`。

## 与 Plugento 集成（P0 / P1 已完成部分）

Plugento 后端配置 `PLUGENTO_MCP_GATEWAY_ENABLED=true`、`PLUGENTO_MCP_GATEWAY_URL=http://127.0.0.1:9100`、`PLUGENTO_MCP_GATEWAY_TOKEN=<与网关一致>` 后：

- 能力清单返回 `mcp-gateway`，管理端「能力接入」分组出现「MCP 网关」菜单（与「路由网关」同级）。
- 管理页经 `/api/v1/admin/mcp-gateway/**` 代理到网关 `/admin/api/**`（复用 Cookie 管理员会话 + 注入内部 Token，写操作审计 `mcp-gateway.config`），支持 MCP Server 登记/编辑/删除/刷新工具与调用日志查看。
- P1：装配 `HttpMcpGatewayClient`（`McpGatewayClient` 端口）；插件清单 `mcp` 字段（`transport=gateway` + `serverRef` + `tools` 白名单）经 `GatewayMcpToolProvider` 注册进 `ToolRegistry`；安装/回滚时经网关校验 `serverRef` 与白名单工具；管理端插件卡片展示「网关接入 / 本地进程」标签；内部产物回调 `POST /api/v1/internal/mcp-gateway/artifacts` 接收网关上传的产物并暂存，由 `ArtifactCollector` 登记后清理。

## 已知边界（P0 / P1）

- 多实例需配置 `PLUGENTO_MCP_GATEWAY_REDIS_URL` 指向同一 Redis 并使用相同前缀，并让 Plugento 的 `PLUGENTO_MCP_GATEWAY_URL` 指向负载均衡/固定入口；未配置 Redis 时仅支持单实例 + 本地 SQLite。多实例下各实例仍各自托管本机上的 stdio 子进程与产物目录（产物上传回调仍指向 Plugento），SSE 80 条回放缓冲为实例本地；带过滤条件的调用日志分页在 Redis 模式下按时间倒序扫描（日志量大后需改索引）。
- 凭据支持 Server 级默认 + 按 workspace 覆盖（覆盖 key 优先）；覆盖只存 key 名回显、明文加密落库。
