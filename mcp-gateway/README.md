# Plugento MCP Gateway

独立的 Go MCP 网关（可选服务，不侵入 Plugento Java 内核）：统一登记 MCP Server（远程 Streamable HTTP/SSE 或网关托管 stdio 子进程），对 Plugento 提供工具发现与调用代理、上游凭据加密保管/注入、调用日志与产物上传回调。

> 当前为 P0 MVP + P1 Plugento 适配：P0 网关服务与 P1 插件接入包（清单 `mcp` 字段、`GatewayMcpToolProvider`、安装网关校验、产物回调接收端点）均已实现，详见 [`spec/extensions/mcp-gateway-plugin-spec.md`](../spec/extensions/mcp-gateway-plugin-spec.md)。

## 目录

```
mcp-gateway/
  cmd/plugento-mcp-gateway/     入口（/v1/mcp 数据面 + /admin/api 管理面）
  internal/config/              环境变量配置
  internal/crypto/              AES-256-GCM 凭据加密
  internal/domain/              Server / Tool / CallLog 类型
  internal/mcp/                 stdio 子进程托管与 Streamable HTTP MCP 客户端
  internal/store/               SQLite（mcp_servers / mcp_call_logs）
  internal/gateway/             HTTP 路由、管理 API、数据面代理、产物回调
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
| `GET /admin/api/calls?page=&size=&serverRef=&status=` | 调用日志分页 |
| `GET /admin/api/calls/{id}` | 单条调用日志 |

Server 输入字段：`ref`（`^[a-z0-9][a-z0-9-]*$`）、`name`、`transport`（`http` / `stdio`）、`url`、`headers`、`secretHeaders`、`command[]`、`cwd`、`env`、`secretEnv`、`timeoutSeconds`、`enabled`。`secretHeaders` / `secretEnv` 只写不回显（返回 `secretHeaderKeys` / `secretEnvKeys`），PATCH 时不传表示保持原值、传 `{}` 表示清空。

## 运行时行为

- **远程 HTTP**：Streamable HTTP 客户端，支持 JSON 与 SSE 响应、`Mcp-Session-Id` 会话头与 `MCP-Protocol-Version`；`secretHeaders` 注入请求头。
- **网关托管 stdio**：按需拉起并在调用间复用，空闲 `IDLE_SECONDS` 回收；独立工作目录（相对路径相对数据目录解析）+ 环境变量白名单（`PATH/HOME/LANG/TEMP/TMP/SYSTEMROOT/SYSTEMDRIVE/USERPROFILE/COMSPEC/WINDIR` + 声明的 `env`/`secretEnv` + `PLUGENTO_ARTIFACT_DIR`）；stderr 保留最近 500 行环形日志；请求超时会结束进程并在下次调用重启。
- **产物回调**：工具结果 `structuredContent.artifacts[{file|dataBase64, name, contentType}]` 由网关收集（stdio 从受托管的产物目录读取文件，远程 HTTP 用 `dataBase64`），在返回前调用 `CALLBACK_URL` multipart 上传（字段 `workspaceId/sessionId/runId/toolCallId/serverRef/tool/name/contentType/file`），回调返回 `{file,name}` 写入结果并清理临时文件；回调未配置或失败时该次调用 `isError=true`。
- 调用日志只记录元数据、耗时、错误与产物名称，不保存完整请求/响应正文。

## 构建与测试

```powershell
# Go 1.26+（本机 scoop 安装的 go shim 在非交互 shell 可能不可用，可直接调用 go.exe）
cd mcp-gateway
go test ./...
go vet ./...
go build -o dist/plugento-mcp-gateway.exe ./cmd/plugento-mcp-gateway
```

Linux 交叉编译：`GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/plugento-mcp-gateway-linux-amd64 ./cmd/plugento-mcp-gateway`。

## 与 Plugento 集成（P0 / P1 已完成部分）

Plugento 后端配置 `PLUGENTO_MCP_GATEWAY_ENABLED=true`、`PLUGENTO_MCP_GATEWAY_URL=http://127.0.0.1:9100`、`PLUGENTO_MCP_GATEWAY_TOKEN=<与网关一致>` 后：

- 能力清单返回 `mcp-gateway`，管理端「能力接入」分组出现「MCP 网关」菜单（与「路由网关」同级）。
- 管理页经 `/api/v1/admin/mcp-gateway/**` 代理到网关 `/admin/api/**`（复用 Cookie 管理员会话 + 注入内部 Token，写操作审计 `mcp-gateway.config`），支持 MCP Server 登记/编辑/删除/刷新工具与调用日志查看。
- P1：装配 `HttpMcpGatewayClient`（`McpGatewayClient` 端口）；插件清单 `mcp` 字段（`transport=gateway` + `serverRef` + `tools` 白名单）经 `GatewayMcpToolProvider` 注册进 `ToolRegistry`；安装/回滚时经网关校验 `serverRef` 与白名单工具；管理端插件卡片展示「网关接入 / 本地进程」标签；内部产物回调 `POST /api/v1/internal/mcp-gateway/artifacts` 接收网关上传的产物并暂存，由 `ArtifactCollector` 登记后清理。

## 已知边界（P0 / P1）

- 仅支持单实例 + 本地 SQLite；业务级重试/限流/熔断、SSE 实时流转图、按 workspace 的凭据隔离为后续阶段。
- `secretEnv` / `secretHeaders` 为网关级单份（未按 workspace 分桶）。
- P2 待实现：SSE 实时流转图、`runId`/`toolCallId` 追踪对齐、限流/熔断/健康探测、从网关目录选择 server 生成清单。
