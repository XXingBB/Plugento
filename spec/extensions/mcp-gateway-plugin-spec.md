# 10 · MCP 网关接入下的插件规范（草案）

> 状态：Active（2026-12-21 定稿：P0 MCP 网关、P1 插件适配、卸载接口、P2 治理（SSE 实时流转图 / 限流熔断健康探测 / 目录一键接入 / 追踪过滤与运行追踪跳转 / 按 workspace 凭据覆盖 / OAuth-OBO / 文档示例）、§8 Agent 级工具范围与 Redis 多实例共享状态均已实现） · 版本：`0.0.1-rc.1` · 更新：2026-12-21
> 架构图：[mcp-gateway-architecture.svg](../architecture/diagrams/mcp-gateway-architecture.svg) · 调用流程：[mcp-gateway-call-flow.svg](../architecture/diagrams/mcp-gateway-call-flow.svg)
> 相关：[extensions-and-slots.md](extensions-and-slots.md)、[architecture/overview.md](../architecture/overview.md)、[api/api.md](../api/api.md)、[ADR-0020](../adr/ADR-0020-mcp-gateway-plugin-contract.md)

## 0. 草案边界

- 本文描述**引入独立 MCP 网关之后**，Plugento 插件如何编写、安装、暴露工具与绑定到 Agent 的目标规范。
- 现状（2026-12-21）：网关接入（`mcp.transport="gateway"`）与本地 stdio（`plugin.json` + `runtime.type=stdio` 本地 MCP 进程）两种形态均已实现，见第 12 节实现记录；存量本地插件规范仍以 [extensions-and-slots.md](extensions-and-slots.md) 为准。
- 前置假设：存在独立 MCP 网关服务，统一登记 MCP Server 并提供工具发现与调用代理。网关自身的传输与内部鉴权以其规格为准；本文只约束 **Plugento 侧契约与插件包格式**。
- 尚未确定的网关对接细节集中在第 10 节；契约定稿后本文转 Active，并同步更新 `extensions-and-slots.md`、`api.md`、`data-model.md`、`frontend/ux.md`。

## 1. 目标与非目标

**目标**

1. 插件从「自带可执行代码的 zip 包」变成「**能力接入包**」（清单 + 技能 + 配置），不再要求写 Python 进程或打包依赖。
2. 任何符合 MCP 协议的 Server（第三方现成 MCP、企业自研 HTTP MCP、经网关托管的服务）登记到网关后，都能以插件形式给 Agent 使用。
3. 连接、传输、鉴权、凭据、健康检查与调用侧审计归网关；安装/启停、清单与技能、Agent 绑定范围、确认策略、产出文件归 Plugento。
4. 现有 stdio 插件与 zip 安装保持兼容（本地开发调试、离线单机、存量插件），可平滑迁移。

**非目标（本草案不涉及）**

- 定义或实现 MCP 网关本身（部署形态、内部存储、管理界面）。
- 插件市场/远程分发、插件代码签名与审核流程。
- 外部运行底座 Agent（`runtime_kind != NATIVE`，如 Claude Code / Codex / Pi）的工具接入：它们的工具由各自运行时自带，不走本文插件链路。
- 替代现有槽位体系：`MCP_HOST` 槽位仍保留，网关模式下新增其实现（网关客户端）。

## 2. 三层模型与职责

| 层 | 内容 | 归属 | 关键契约 |
| --- | --- | --- | --- |
| MCP Server | 真正实现工具的服务（读表、查业务系统、调 API…） | 业务系统 / 插件开发者 / 第三方 | MCP 协议（推荐 Streamable HTTP；stdio 仅限本地/兼容）：`tools/list`、`tools/call`、`annotations` |
| MCP 网关 | 登记 MCP Server、连接与传输托管、鉴权与凭据注入、超时重试、健康检查、调用审计、工具清单缓存 | 平台独立服务 | 网关管理 API + 内部调用 API（第 10 节待定） |
| Plugento 插件接入包 | `plugin.json` + `skills/*.md`（+ 可选 `README.md`） | 实施人员 / 管理员 / 插件作者 | 本文第 3–6 节 |
| Plugento 内核 | 清单校验、安装/启停/卸载、工具注册与过滤、Agent 绑定、确认策略（`PolicyProvider`）、审计、产出文件登记 | Plugento | 现有 `McpHost` / `ToolProvider` / `ToolRegistry` + 新增网关适配 |

**形态（2026-12-21 已拍板）**

- 网关为独立 `mcp-gateway/` Go 模块（Go 1.26 + `modernc.org/sqlite`，单二进制），与模型路由网关同构；数据面 `/v1/mcp/*`，控制面 `/admin/api/*` 仅回环访问。
- 管理端在「能力接入」分组与「路由网关」**同级**新增「MCP 网关」菜单（能力 `mcp-gateway`，开关 `PLUGENTO_MCP_GATEWAY_ENABLED`），经 Java 代理 `/api/v1/admin/mcp-gateway/**` 访问并复用 Cookie ADMIN 会话 + 内部 Token。
- 网关同时支持**远程 Streamable HTTP / SSE MCP** 与**网关托管 stdio 子进程**（见 3.1）。
- 产出文件采用**网关上传回调**（见第 6 节）；上游凭据默认由网关加密保管（见第 7 节）。

**边界规则（必须保持）**

- **确认决策留在 Plugento 内核**：是否弹确认卡由 `trustLevel` + MCP `annotations.readOnlyHint/destructiveHint` + `PolicyProvider` 决定，网关不得代为放行。
- **上游凭据只归网关**：网关模式下插件清单和 Plugento 数据库都不保存上游系统密钥（stdio 兼容模式例外）。
- **工具对外命名不变**：仍是 `{pluginId}__{toolName}`，模型、确认卡、追踪、审计不感知网关。

## 3. 两种插件形态

| 形态 | 清单标志 | 运行位置 | 适用场景 | 状态 |
| --- | --- | --- | --- | --- |
| 网关接入（生产默认） | `mcp.transport = "gateway"` + `mcp.serverRef` | 网关登记的 MCP Server（远程或网关托管） | 企业系统接入、第三方 MCP、自研 HTTP MCP | 已实现（2026-12-21） |
| 本地 stdio（兼容/开发） | 顶层 `runtime.type = "stdio"`（现有格式） | Plugento 主机上的子进程，由 `StdioMcpHost` 拉起 | 本地开发调试、离线单机、存量插件 | 已实现 |

- 同一插件**不得同时声明 `mcp` 与 `runtime`**（校验拒绝）；`kind=tool-plugin` 必须二选一。
- 现有 `runtime.command[0]` 填 `http(s)://` 直连的预留写法**不再作为正式形态**；有网关后统一用 `mcp.transport="gateway"`，该写法在网关就绪后废弃。
- `kind` 仍支持 `tool-plugin` 以外的平台扩展类型（harness、policy 等）；这些类型继续走本地扩展/槽位机制，不在本文网关插件范围内。

### 3.1 网关托管 stdio 子进程（已拍板，P0 包含）

远程 HTTP MCP 之外，网关还托管管理员登记的 stdio MCP Server，供没有公网 HTTP 入口的工具插件（如 `excel-mcp` 与自研 Python/TS/Java 工具）接入：

- **登记信息**：名称、`transport=stdio`、`command[]`（可执行文件 + 参数）、`cwd`（独立工作目录）、超时、`env` 与 `secretEnv`（secret 加密保存、只回显名称/脱敏值）、启用状态。
- **进程生命周期**：按需懒启动并在多次调用间复用；空闲回收（默认 10 分钟，可配）；进程崩溃或超时后按退避重连一次并记录 `lastError`；可手动重启/停止。
- **隔离与日志**：独立工作目录 + 环境变量白名单（仅注入声明的 env/secretEnv 与基础 `PATH/HOME/LANG`）；stderr 按 server 写入环形日志（保留 500 行，接口可取最近 N 行），stdout 专用于 MCP 协议；P0 为进程级隔离，容器沙箱留作后续增强。
- **工具发现与调用**：网关完成 MCP `initialize` 握手，`tools/list` 结果缓存并透传给 Plugento；`tools/call` 经网关转发，超时/错误归一化。
- **安全约束**：命令与工作目录只能由 ADMIN 配置并审计；不得执行未在网关登记的任意命令；密钥不落日志与响应。

## 4. 插件清单 `plugin.json`（`plugento/v1` 增量）

在现有字段基础上新增可选对象 `mcp`，其余字段沿用 [extensions-and-slots.md](extensions-and-slots.md#2-插件清单-pluginjson) 的校验规则。

### 4.1 网关接入示例（目标形态）

```json
{
  "apiVersion": "plugento/v1",
  "id": "excel",
  "name": "Excel 表格",
  "version": "0.1.0",
  "kind": "tool-plugin",
  "contractVersion": "tools/v1",
  "description": "读写 xlsx / csv：列工作表、读表、两表比对、生成差异结果表",
  "trustLevel": "verified",
  "mcp": {
    "transport": "gateway",
    "serverRef": "excel-mcp",
    "tools": ["list_sheets", "read_table", "diff_tables", "write_result"],
    "timeoutSeconds": 60
  },
  "skills": [
    {
      "key": "excel-reconcile",
      "name": "两表对账",
      "description": "上传两张表，按主键比对缺失与字段不一致，并生成差异表",
      "file": "skills/excel-reconcile.md"
    }
  ],
  "config": []
}
```

### 4.2 字段规则

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| `apiVersion` | 是 | 仍只接受 `plugento/v1`（增量字段向后兼容，不升版本号） |
| `id` | 是 | 小写字母/数字/连字符，`^[a-z0-9][a-z0-9-]*$`；对外工具前缀 |
| `name` / `version` / `description` | 是 / 是 / 否 | 沿用现有规则 |
| `kind` | 是 | 网关插件固定 `tool-plugin` |
| `trustLevel` | 否 | `builtin` / `verified` / `community`（默认 `community`），确认策略见第 5.3 节 |
| `mcp` | 二选一 | 网关接入对象；与 `runtime` 互斥 |
| `mcp.transport` | 是 | 仅 `"gateway"`（本地调试请直接使用 `runtime`） |
| `mcp.serverRef` | 是 | 网关中登记的 MCP Server 标识，`^[a-z0-9][a-z0-9-]*$`；引用不存在的 server 时安装/启用失败，不得静默通过 |
| `mcp.tools` | 否 | 工具白名单：字符串数组，或 `"*"`（全部工具），缺省 `"*"`；不能混用。安装/启用时校验白名单内工具均存在于网关 `tools/list`，未知工具名报错（防笔误） |
| `mcp.timeoutSeconds` | 否 | 默认 `60`；实际以网关上限为准，超出时取较小值 |
| `skills[]` | 否 | 沿用 `key/name/description/file`（`file` 必须在包内且不逃逸）；新增可选 `tools: string[]`，声明该技能建议使用的工具，仅用于管理端展示与 Agent 配置提示，不替代 `mcp.tools` 白名单 |
| `config[]` | 否 | 沿用现有结构（`key/label/type/required/default/description/options`），网关模式下用于**非敏感参数**；网关模式出现 `type: "secret"` 时校验拒绝（上游密钥归网关） |
| `minHostVersion` / `contractVersion` / `capabilities` / `resource` | 否 | 沿用现有规则 |

### 4.3 兼容规则（stdio 本地插件）

- 未声明 `mcp`、声明 `runtime.type="stdio"` 的插件继续按现有规则校验与运行（`PLUGENTO_ARTIFACT_DIR`、`PLUGENTO_CONFIG_*` 注入等不变）。
- 同时声明 `mcp` 与 `runtime`、或两者都缺失的 `tool-plugin` → 校验失败并给出明确错误。
- 管理端插件卡片按清单形态显示标签：`网关接入`（展示 `serverRef` 与网关侧工具数）/ `本地进程`。

## 5. 工具发现、命名与调用

### 5.1 命名与路由

- 对外工具名保持 `{pluginId}__{toolName}`（例：`excel__diff_tables`）；`serverRef` 不对模型暴露。
- 调用链：`ToolGateway` → `McpToolProvider`（网关适配）→ 网关 → `serverRef` 对应 MCP Server 的 `toolName`。
- 网关模式下 `tools/list` 结果由 Plugento 侧缓存；插件安装、启用、配置保存、手动刷新或网关推送工具变更时失效重拉。
- 只允许调用 `mcp.tools` 白名单内的工具；`tools/call` 结果转换为现有 `ToolResult`（文本 + `structuredContent` + `isError`）。

### 5.2 自研 MCP Server 编写约定

1. **协议与传输**：使用官方 MCP SDK（Python / TypeScript / Java 等）实现 Streamable HTTP 服务，部署后登记到网关；本地调试可用 stdio。
2. **工具命名**：`snake_case`，≤64 字符，全局在 server 内唯一；描述用中文写清「做什么、什么时候用、输入含义」，帮助模型正确选择。
3. **入参 Schema**：标准 JSON Schema，必填项、枚举、格式（日期/文件引用）写全，并提供 `description`；避免让模型猜参数。
4. **annotations 如实标注**：只读工具 `readOnlyHint=true, destructiveHint=false`；会写文件/改系统的工具 `readOnlyHint=false, destructiveHint=true`。`community` 插件的注解不被信任，所有调用仍会确认。
5. **返回内容**：`content` 返回给用户看的简短文本摘要；机器可读数据放 `structuredContent`；失败返回 `isError=true` 与可读错误信息，不要把堆栈或密钥回传。
6. **无状态与幂等**：调用可能重试；写操作尽量幂等或带幂等键；遵守 `timeoutSeconds`，长任务拆分为「提交任务 + 查询结果」工具。
7. **凭据与租户**：不得在工具参数、响应、日志中输出密钥；上游鉴权由网关在转发时注入（具体头/令牌格式待网关定义，见第 10 节）。
8. **文件处理**：网关模式下远端工具不依赖 Plugento 本机路径；输入文件与产出文件按第 6 节契约传递。

### 5.3 确认策略（不变）

- `builtin` / `verified`：`readOnlyHint=true` 的工具自动执行，其余（写操作）走确认卡；
- `community`（默认）：所有工具调用前都需要人工确认，不论 annotations；
- 需要确认时 Run 进入 `WAITING_CONFIRMATION`，工作台展示确认卡，`POST /api/v1/runs/{runId}/confirm` 决定继续或拒绝；
- 网关不得绕过或替代上述判定。

## 6. 产出文件（已定：网关上传回调）

- **本地 stdio 模式**：沿用 `PLUGENTO_ARTIFACT_DIR` + `structuredContent.artifacts[{file, name}]`，内核校验不逃出产出目录后登记 `files(kind=ARTIFACT)` 并推送 `artifact.created`。
- **网关模式（网关上传回调）**：
  1. 上游工具在结果中用 `structuredContent.artifacts[]` 声明产物（`name`、`contentType`、`sha256` 等）；网关负责从上游收集文件内容（内联 base64 或网关可拉取的短时引用，由网关与 MCP Server 约定；托管 stdio server 可写入网关指定的临时产物目录）。
  2. 网关在返回 `tools/call` 之前，调用 Plugento 内部上传回调 `POST /api/v1/internal/mcp-gateway/artifacts`：共享内部 Token 认证，流式/multipart 上传，携带 `workspaceId`、`sessionId`、`runId`、`toolCallId`、`name`、`contentType`、`sha256`。
  3. Plugento 校验回调 Token、Run 归属（workspace/session）、文件名与大小（默认单文件 ≤20MB，可配）后，写入产出目录暂存区 `artifactsRoot/gateway-<runId>/<uuid>__<name>`，返回 `{file, name}`（相对产出目录的引用）。
  4. 网关把 `{file, name}` 放入返回结果的 `structuredContent.artifacts`；`GatewayMcpToolProvider` 转换为 `ArtifactRef(file, name)`，由现有 `ArtifactCollector` 校验路径、复制到 Run 目录、登记 `files(kind=ARTIFACT)` 并推送 `artifact.created`。
  5. 产物声明了但回调上传失败（超限、校验失败、网络错误）时，本次工具调用返回 `isError=true` 与可读错误，不静默丢弃产物。
- 暂存区文件在登记完成后删除或按保留期（默认 24 小时）清理；回调接口只接受回环/内网且携带内部 Token 的请求，长期凭据不得出现在回调参数或日志中。

## 7. 凭据与配置

| 模式 | 配置（非敏感） | 上游凭据 | 注入方式 |
| --- | --- | --- | --- |
| 网关接入 | `plugin.json` 的 `config[]`，管理端按现有表单渲染并保存 | 保存在网关的 server 配置中（按工作区/租户） | 网关转发调用时注入；Plugento 不保存、不记录 |
| 本地 stdio | 同现有 | 清单 `config[]` 的 `secret` 字段，Plugento `SecretBox` 加密 | 以 `PLUGENTO_CONFIG_<key>` 环境变量注入子进程（现状） |

- 网关模式保存配置后触发工具清单缓存失效并重置对应 provider；不重建远端进程（网关托管）。
- **按 workspace 凭据覆盖（已实现）**：网关保留 Server 级默认凭据，并新增 `mcp_server_workspace_credentials`（`server_id + workspace_id` 唯一）保存每个工作区的 `secretHeaders`/`secretEnv` 密文；管理端点 `GET/PUT/DELETE /admin/api/servers/{ref}/credentials`（只回显 key 名称）。数据面按请求 `workspaceId` 选择客户端：存在覆盖时按 `(server, workspace)` 独立缓存 HTTP 头或 stdio 进程，覆盖 key 优先于 Server 级；未配置的工作区回退 Server 级凭据。
- **OAuth / OBO 令牌换取（已实现，HTTP 传输）**：`mcp_server_oauth` 表保存 `flow`（`client_credentials` / `token_exchange` / `obo`）、`tokenUrl`、`clientId`、`clientSecret`（密文）、`scope`、`audience`、`userIdParam`；换取到的令牌按 `(server, flow, userId, userToken 摘要)` 缓存并注入 `Authorization: Bearer`。
  - `client_credentials`：服务级 OAuth 客户端凭据；
  - `token_exchange`：RFC 8693 令牌交换，需要数据面传入 `userToken`（缺失时返回明确错误）；
  - `obo`：有 `userToken` 时走 token_exchange，否则走 `client_credentials` 并附加 `userIdParam=<userId>`（支持 `requested_subject` / `login_hint` 类 IdP）。
  - 数据面携带 `userId` / `userToken`：Plugento 侧 `ToolInvocationContext`、`McpGatewayCallRequest`、`HttpMcpGatewayClient` 已透传 Run 所属 `userId`（`userToken` 预留供未来企业 IdP 用户令牌透传）；管理端点 `GET/PUT/DELETE /admin/api/servers/{ref}/oauth` 与管理端「OAuth/OBO」弹窗。
- 审计：Plugento 侧继续通过现有确认链路、运行追踪与操作审计记录工具调用；网关侧记录调用日志（含 `workspaceId`/`runId`/`toolCallId`，`GET /admin/api/calls` 支持 `runId`/`toolCallId` 过滤）；管理端调用日志行提供「追踪」跳转到 Plugento 运行追踪；两边通过 `runId`/`toolCallId` 关联。

## 8. Agent 级工具范围（按 Agent 绑定插件）〔已实现 2026-12-21〕

**现状问题**：`ToolRegistry.listDescriptors()` 把全部已启用插件的工具交给模型；Agent 的 `skill_keys_json` 仅影响提示词，不限制工具。插件变多后，每个 Agent 都能看到所有插件工具。

**目标规范**：

1. `agent_profiles` 新增可空列 `plugin_keys_json`（迁移，JSON 字符串数组），表示该 Agent 可用的插件 id：
   - `NULL`（未设置）：兼容 rc.1 行为，可见工作区全部已启用插件工具；
   - 数组（含 `[]`）：仅可见所列插件提供的工具，且插件必须已启用；`[]` 表示不授予任何插件工具。
2. `skill_keys_json` 保持不变，仍只影响系统提示词；技能 `skills[].tools` 只做展示提示（字段解析随网关插件清单一起实现）。
3. 运行时：
   - `ChatService` 构造 `HarnessRequest.tools` 时按 Agent 的 `pluginKeys` 过滤 `ToolRegistry.listDescriptors()`；
   - `ToolGateway` 执行前按同一范围二次校验目标工具（防止模型伪造工具名），越权返回错误码 `TOOL_NOT_ALLOWED`；
   - 调用前校验插件启用状态与白名单，插件停用后运行中的 Run 也不得继续调用。
4. 管理端：Agent 向导「能力配置」步骤增加「可用插件」多选（列出已启用工具插件及工具数量），保存为 `pluginKeys`；Agent 卡片可展示已绑定插件标签。

## 9. 安装、启停、版本与卸载（相对现状的变化）

- **安装网关插件**：上传的 zip 只包含 `plugin.json` + `skills/`（+ 可选 `README.md`），不再携带 `server.py`/依赖；安装时校验清单，并通过网关确认 `serverRef` 存在、白名单工具均在 `tools/list` 中。校验失败直接返回错误、不写入安装记录。后续可支持从网关目录直接选择生成插件清单。
- **启停**：只切换本工作区 `extension_installations.enabled` 与 `ToolRegistry` 可见性，不启停网关进程；MCP Server 本身启停与健康归网关管理。
- **版本与回滚**：`extension_install_versions` 归档插件清单与技能（不含网关 server 版本）；网关 server 版本由网关侧独立管理。插件卡片分别展示「插件版本」与「网关 server 状态 / 工具数」。
- **卸载（新增）**：`DELETE /api/v1/extensions/{id}`，仅允许非内置、非目录扫描加载的插件（即管理端安装或网关接入的插件）；其他 workspace 仍有该扩展安装记录时拒绝（400），否则移除本 workspace 的安装记录与版本归档、从 `ToolRegistry` 注销、审计动作 `extension.uninstall`；不删除网关中的 MCP Server。
- **兼容**：存量 zip/stdio 插件继续可用；管理端插件页（ADR-0019）的卡片结构不变，仅增加接入形态标签与网关状态。

## 10. 网关对接契约（已定与待定）

**已拍板（2026-12-21）**

- **形态与技术栈**：独立 `mcp-gateway/` Go 模块（Go 1.26 + `modernc.org/sqlite` 单二进制，参考模型路由网关）；内部调用鉴权使用共享 Token（建议环境变量 `PLUGENTO_MCP_GATEWAY_URL`、`PLUGENTO_MCP_GATEWAY_TOKEN`，只放部署环境不入库）。
- **管理端入口**：能力接入分组与「路由网关」同级「MCP 网关」，能力 `mcp-gateway`，经 `/api/v1/admin/mcp-gateway/**` 代理（复用 Cookie ADMIN + 注入内部 Token）。
- **传输托管**：远程 Streamable HTTP / SSE MCP **与**网关托管 stdio 子进程都支持（P0 包含，见 3.1）。
- **产出文件**：网关上传回调（见第 6 节）。
- **凭据**：默认由网关加密保管并按 workspace/租户注入（OAuth/OBO 作为后续增强）。

**仍待细化（实现时冻结）**

1. 数据面/管理面具体端点与错误码格式（架构图给出的 `/v1/mcp/tools/list`、`/v1/mcp/tools/call`、`/admin/api/*` 为初稿命名）。
2. OAuth / OBO 换取用户级令牌与上下文传递字段（已实现：`client_credentials` / `token_exchange` / `obo` + 数据面 `userId/userToken`；Plugento 透传 `userId`，企业 IdP 用户令牌需后续由登录链路提供）。
3. `notifications/tools/list_changed` 透传、缓存 TTL 与手动刷新。
4. 调用追踪关联：`runId` / `toolCallId` / `workspaceId` 在网关日志与 Plugento Trace 间的对齐格式。
5. 多工作区凭据隔离（已实现）：Server 登记全局共享；凭据默认 Server 级，支持按 workspace 覆盖（`mcp_server_workspace_credentials` + `/admin/api/servers/{ref}/credentials`）。
6. 超时/重试/限流默认值（建议网关负责连接级重试，业务级幂等由工具保证）。

## 11. 实施顺序（已按拍板更新）

1. ~~**P0 MCP 网关 MVP**（`mcp-gateway/` Go 单二进制 + SQLite）：server 登记（远程 HTTP + 托管 stdio 子进程）、`tools/list` 缓存、`tools/call` 代理、内部 Token、凭据加密保管/注入、调用日志、Admin API；Plugento 侧新增同级菜单「MCP 网关」、后端代理 `/api/v1/admin/mcp-gateway/**` 与能力开关 `mcp-gateway`、基础管理页~~ 已于 2026-12-21 实现（见第 12 节）。
2. ~~**P1 Plugento 适配**：插件清单 `mcp` 字段校验、`GatewayMcpClient`（`MCP_HOST` 槽位网关实现，保留 `StdioMcpHost` 兼容）、安装时网关校验 `serverRef`/工具白名单、插件页接入形态标签、产物上传回调接口（`POST /api/v1/internal/mcp-gateway/artifacts`）与 `ArtifactCollector` 衔接~~ 已于 2026-12-21 实现（见第 12 节；实际以 `McpGatewayClient` 端口 + `GatewayMcpToolProvider` 接入 `ToolRegistry`，未改 `MCP_HOST` 槽位，`StdioMcpHost` 保持兼容）。
3. ~~**P2 治理与体验**：卸载接口、SSE 实时流转图、`runId`/`toolCallId` 追踪对齐（日志过滤 + 界面筛选）、限流/熔断/健康探测、从网关目录选择 server 生成清单（`POST /api/v1/extensions/gateway` + 管理端弹窗）、文档与示例（excel 网关版）与测试~~ 已于 2026-12-21 实现（见第 12 节）。
4. ~~迁移与接口：`agent_profiles.plugin_keys_json`、运行时工具过滤 + `TOOL_NOT_ALLOWED` 二次校验、Agent 向导「可用插件」多选~~ 已于 2026-12-21 实现（`V20261221100000__agent_plugin_keys.sql`、`AgentProfileService`、`ChatService`、`ToolGatewayImpl`、管理端 Agent 向导/卡片）；`skills[].tools` 随网关清单实现。
5. ~~多实例共享状态（Redis 模式）~~ 已于 2026-12-21 实现（见第 12 节与 [ADR-0021](../adr/ADR-0021-mcp-gateway-redis-shared-state.md)）。

## 12. P0 / P1 实现记录（2026-12-21）

- **网关服务**：`mcp-gateway/` 独立 Go 模块（Go 1.26 + `modernc.org/sqlite`；`cmd/plugento-mcp-gateway`、`internal/{config,crypto,domain,mcp,store,gateway}`、`README.md`）。
  - 数据面：`POST /v1/mcp/tools/list`、`POST /v1/mcp/tools/call`、`GET /healthz`（内部 Bearer Token = `PLUGENTO_MCP_GATEWAY_TOKEN`）。
  - 管理 API：`overview`、`servers`（GET/POST）、`servers/{ref}`（GET/PATCH/DELETE）、`servers/{ref}/refresh`（POST）、`servers/{ref}/tools`（GET）、`calls`（GET 分页）、`calls/{id}`（GET）。
  - Server 登记：`http` 支持 `url/headers/secretHeaders`（Streamable HTTP，JSON 或 SSE 响应、`Mcp-Session-Id`、`MCP-Protocol-Version`）；`stdio` 支持 `command[]/cwd/env/secretEnv`（懒启动、复用、`IDLE_SECONDS` 空闲回收、独立 cwd + 环境变量白名单、stderr 500 行环形日志、超时杀进程）。`secretHeaders`/`secretEnv` 用 `PLUGENTO_MCP_GATEWAY_SECRET_KEY` 派生 AES-256-GCM 加密，接口只回显 `secretHeaderKeys`/`secretEnvKeys`；PATCH 不传保持、传 `{}` 清空。
  - 存储：SQLite `mcp_servers`（含 `tools_json` 缓存、`last_error`）与 `mcp_call_logs`（元数据、耗时、错误、产物名，不存正文）。
  - 产物上传回调：网关解析 `structuredContent.artifacts[{file|dataBase64,name,contentType}]`，stdio 从托管产物目录读取文件、远程 HTTP 用 base64；调用 `PLUGENTO_MCP_GATEWAY_CALLBACK_URL` multipart 上传（字段 `workspaceId/sessionId/runId/toolCallId/serverRef/tool/name/contentType/file`，Bearer `PLUGENTO_MCP_GATEWAY_CALLBACK_TOKEN`），回调返回 `{file,name}` 改写结果并清理临时文件；未配置或失败 → 该次调用 `isError=true`（「产物上传失败」）。Plugento 接收端点见下方 P1 记录。
  - 环境变量与部署说明见 `spec/operations/security-and-config.md` §5.5、`.env.example` 与 `mcp-gateway/README.md`。
- **Plugento 侧**：`McpGatewayConfiguration` / `McpGatewayProperties` / `McpGatewayAdminProxyController`（能力 `mcp-gateway`、代理 `/api/v1/admin/mcp-gateway/**`、白名单 `overview/servers*/calls*`、写操作审计 `mcp-gateway.config`）；`application.yml` 新增 `plugento.mcp-gateway.enabled/base-url/token`；管理端新增与「路由网关」同级的「MCP 网关」菜单与基础管理页（`frontend/apps/admin/src/McpGatewayPanel.tsx`）。
- **测试与 CI**：`mcp-gateway` Go 测试（鉴权/CRUD/托管 stdio/HTTP MCP/产物回调）、`McpGatewayAdminProxyIntegrationTest`；CI 新增 `mcp-gateway` job。
- **P1 Plugento 适配（2026-12-21 已实现）**：
  - 清单与校验：`ExtensionManager` 解析 `mcp`（`transport=gateway`、`serverRef`、`tools` 白名单或 `"*"`、`timeoutSeconds`）与 `skills[].tools`；`mcp` 与 `runtime` 互斥、仅 `tool-plugin` 可用、网关模式禁止 `config[].type=secret`。
  - 运行时：`kernel-api` 新增 `McpGatewayClient` / `McpGatewayCallRequest` / `McpArtifactStagingApi` / `ToolInvocationContext`；`GatewayMcpToolProvider` 缓存网关 `tools/list`、按白名单过滤并加 `{pluginId}__` 前缀、调用透传 `workspaceId/sessionId/runId/toolCallId`；`ToolProvider.invoke(name, args, context)` 默认方法保持旧实现兼容；`plugento-web` 提供 `HttpMcpGatewayClient`（仅 `plugento.mcp-gateway.enabled=true` 时装配）。
  - 安装/回滚：`ExtensionInstallService` 经网关校验 `serverRef` 存在且白名单工具齐全，失败不落安装记录；`ExtensionView` 增加 `serverRef`，管理端插件卡片展示「网关接入 · serverRef / 本地进程」标签。
  - 产物回调：`POST /api/v1/internal/mcp-gateway/artifacts`（multipart，Bearer `PLUGENTO_MCP_GATEWAY_TOKEN`，`AuthFilter` 放行该路径）→ `McpArtifactStagingService` 校验 Run 归属与大小（`plugento.mcp-gateway.max-artifact-mb`，默认 20MB）写入 `artifacts/gateway-<runId>/`，`ArtifactCollector` 收集后清理暂存文件；审计 `mcp-gateway.artifact`。
  - 卸载：`DELETE /api/v1/extensions/{id}`（审计 `extension.uninstall`）——仅非内置且管理端安装的插件；其他 workspace 仍有该扩展安装记录时 400，否则删除本 workspace 的 `extension_configs` / `extension_install_versions` / `extension_installations` 记录（运行态共享），`ToolRegistry.unregister` + `ExtensionManager.unregisterPlugin`，清理安装目录与 `.versions/<id>`，同 id 的目录插件重新加载；`ExtensionView` 增加 `removable`，管理端插件卡片对可卸载插件显示「卸载」确认。
  - 测试：`ExtensionManagerMcpTest`、`GatewayMcpToolProviderTest`、`McpArtifactStagingServiceTest`、`McpGatewayAdminProxyIntegrationTest`；`application.yml` 上调 multipart 上限（25MB/30MB）。
- **P2 SSE 实时流转图（2026-12-21 已实现）**：
  - 网关：新增 `internal/hub` 事件总线（最近 80 条环形缓冲、慢客户端丢弃）与 `GET /admin/api/stream` SSE（Bearer 内部 Token、15s 心跳）；`handleToolsCall` 在开始时发布 `call.started`、成功发布 `call.completed`（含 `durationMs`/`artifacts`）、失败发布 `call.failed`（含 `error`/`durationMs`），事件携带 `id/serverRef/serverName/toolName/workspaceId/runId/toolCallId`；`overview` 增加 `activeCalls`。
  - Plugento 代理：`McpGatewayAdminProxyController` 白名单加入 `stream` 并做 SSE 逐块透传（关闭缓冲、逐块 flush）。
  - 管理端：`McpGatewayPanel` 顶部新增「实时流转」SVG（Plugento Agent → MCP 网关 → MCP Server 节点；进行中/成功/失败三色流动虚线与光点，完成/失败保留 9s；Server 节点显示调用中/完成耗时/产物数/失败原因；SSE 断线 2.5s 重连；调用日志随完成事件自动刷新）。
  - 测试：Go `TestCallEventsAndEventStream`（事件发布 + SSE 回放）与 `McpGatewayAdminProxyIntegrationTest` 的 `/stream` 透传断言。
- **P2 其余治理（2026-12-21 已实现）**：
  - 限流：每 Server 固定窗口每分钟上限（`PLUGENTO_MCP_GATEWAY_RATE_LIMIT_PER_MINUTE`，默认 120，0 关闭），超限返回 429 + `error` 字段并记录失败调用日志。
  - 熔断：只统计传输/协议错误，连续达到 `..._CIRCUIT_FAILURE_THRESHOLD`（默认 5）后打开 `..._CIRCUIT_COOLDOWN_SECONDS`（默认 30s），期间调用返回 503；冷却后半开允许一次探测，成功恢复、失败立即重开；`ServerView` 暴露 `circuitOpen`/`circuitFailures`，管理端卡片显示「熔断中」。
  - 健康探测：后台按 `..._HEALTH_INTERVAL_SECONDS`（默认 60s，0 关闭）对启用 Server 调用 `tools/list` 刷新工具缓存、`lastError` 并参与熔断状态。
  - 追踪过滤：网关 `GET /admin/api/calls` 支持 `runId`/`toolCallId` 过滤，管理端调用日志新增两个筛选框；SSE 事件与日志同时携带 `workspaceId/runId/toolCallId` 与 Plugento Trace 对齐。
  - 目录一键接入：`POST /api/v1/extensions/gateway` 按 `{id,name,description?,serverRef,tools?,trustLevel?}` 生成 `plugin.json`（`mcp.transport=gateway`）并复用 zip 安装/网关校验流程（审计 `extension.install`）；管理端插件页「从 MCP 网关接入」弹窗读取网关 Server 与工具，选择后自动生成并安装。
  - 文档与示例：新增 [docs/plugin-development.md](../../docs/plugin-development.md) 第 7 节与网关版模板 `plugins/_gateway-template/`；`.env.example`、`mcp-gateway/README.md`、`security-and-config.md` 补充治理环境变量与行为。
  - 测试：Go `TestRateLimit`、`TestCircuitBreaker`、调用日志 `runId/toolCallId` 过滤断言；Java `McpGatewayAdminProxyIntegrationTest` 覆盖 `/api/v1/extensions/gateway` 安装与卸载。
- **按 workspace 凭据覆盖（2026-12-21 已实现）**：
  - 网关：SQLite 新增 `mcp_server_workspace_credentials`；`clientFor(server, workspaceID)` 按 `(server, workspace)` 缓存客户端（存在覆盖时独立 HTTP 头 / stdio 进程，覆盖 key 优先并合并 Server 级默认凭据）；`tools/list` 数据面与 `tools/call` 均使用请求 `workspaceId`；新增 `GET/PUT/DELETE /admin/api/servers/{ref}/credentials`；Go `TestWorkspaceCredentialOverride` 验证 `workspaceId=5` 用覆盖、其他工作区仍用默认、删除后回退。
  - Plugento：`McpGatewayClient.listTools(serverRef, workspaceId)` 默认重载；`HttpMcpGatewayClient` 携带 workspaceId；`ExtensionInstallService` 安装/回滚校验按工作区拉取工具。
  - 管理端：MCP Server 卡片新增「工作区凭据」弹窗（工作区 ID、密钥请求头/密钥环境变量 JSON、保存/清除覆盖）。
- **OAuth / OBO 与运行追踪跳转（2026-12-21 已实现）**：
  - 网关：新增 `mcp_server_oauth` 表与 `/admin/api/servers/{ref}/oauth`；HTTP 客户端支持动态 `Authorization` 头（`mcp.NewHTTPClientWithProvider`）；令牌缓存；数据面 `tools/list`/`tools/call` 接收 `userId`/`userToken` 并通过 context 传入；`TestOAuthClientCredentialsAndOBO` 覆盖 client_credentials 缓存、obo 用户参数、token_exchange 缺失用户令牌报错、删除后回退。
  - Plugento：`ToolInvocationContext` 增加 `userId/userToken`（4 参构造兼容）；`ToolGatewayImpl` 通过 `SessionMapper.findUserIdById` 填写 `userId`；`McpGatewayCallRequest`/`HttpMcpGatewayClient` 透传。
  - 管理端：MCP 网关页 Server 卡片新增「OAuth/OBO」弹窗与 `OAuth · flow` 标签；调用日志新增「运行」列，点击「追踪」切换到运行记录并打开对应 Run 详情抽屉。
- **多实例共享状态（Redis，2026-12-21 已实现，见 [ADR-0021](../adr/ADR-0021-mcp-gateway-redis-shared-state.md)）**：
  - 配置：`PLUGENTO_MCP_GATEWAY_REDIS_URL`（`redis://` / `rediss://`，留空保持单实例 SQLite + 进程内状态）与 `PLUGENTO_MCP_GATEWAY_REDIS_PREFIX`（默认 `mgw:`）。
  - 存储抽象：`internal/store/backend.go` 定义 `store.Backend`；`internal/store/redis.go` 实现 `RedisStore`，Server 配置（`servers:byref` / `servers:next` / `server:<id>`，工具与错误刷新用 WATCH 乐观锁）、workspace 凭据（`wscreds:<serverID>`）、OAuth 配置（`oauth:<serverID>`）与调用日志（`calls` ZSET + `call:<id>`）存 Redis；密文仍为 `enc:v1:`（密钥仅来自 `PLUGENTO_MCP_GATEWAY_SECRET_KEY`）。
  - 运行时共享：实时事件经 Redis Pub/Sub `events` 频道广播（信封带实例 origin，去重后注入本地 Hub，各实例 `/admin/api/stream` 均可收到任意实例调用事件）；管理端变更经 `control` 频道广播 `server.invalidate`，其他实例丢弃缓存客户端并在 OAuth 变更时清理令牌缓存；限流用 Lua `INCR + PEXPIRE`（固定分钟窗口）；熔断用 Lua 读取 Redis `TIME` 维护共享 Hash（`failures/openUntil/lastError`，半开判定与成功清零原子化）；OAuth 令牌缓存存 Redis（TTL = `expires_in - 15s`）；`activeCalls` 用 ZSET 记录进行中 callId，读取时惰性清理超过请求超时上限的残留。
  - 约束：Redis 故障时限流/熔断按放行处理并记录日志，配置/日志读写报错而不静默回退 SQLite；stdio 子进程与产物目录按实例本地托管（各实例各自拉起子进程）；SSE 80 条回放缓冲为实例本地；Redis 模式下带过滤条件的调用日志分页按时间倒序扫描（日志量大后需改索引结构）。
  - 测试与 CI：Go `TestRedisSharedStateAcrossInstances`、`TestRedisSharedRateLimitAndCircuitBreaker`、`TestRedisSharedCredentialsOAuthAndInvalidation`（双实例共享 Redis，覆盖配置/日志/SSE/限流/熔断/workspace 凭据/控制消息失效/OAuth 令牌缓存/活跃调用数）；测试优先读 `MCP_GATEWAY_TEST_REDIS_URL`，未设置时自动拉起本机 `redis-server`，都没有则跳过；CI `mcp-gateway` job 增加 `redis:7` service 并注入 `MCP_GATEWAY_TEST_REDIS_URL`。
- **工具级管理与 Mock MCP（2026-12-21 已实现）**：
  - 网关：数据面 `tools/call` 主体抽成 `serveToolsCall`；新增 `POST /admin/api/servers/{ref}/tools/call`（管理端试调用，请求可带 `workspaceId/runId/sessionId/toolCallId/userId/userToken`，与数据面共用限流/熔断/凭据/OAuth/产物回调/调用日志/SSE 事件）；Go `TestAdminToolCall` 覆盖成功调用、省略 `arguments`、缺 `tool` 400、未知 server 404 与调用日志记录。
  - 管理端：「MCP 网关」页 Server 卡片增加「查看工具（N）」按钮，打开工具清单抽屉（名称、只读/写操作/破坏性标签、描述、可展开入参 Schema）；每个工具「试调用」弹窗输入 JSON 参数与可选工作区 ID / 用户 ID / 用户令牌 userToken，展示返回内容、`structuredContent`、产物与错误。
  - 修复：`McpGatewayAdminProxyController` 写方法白名单补充 `PUT`（此前 `/oauth` 与 `/credentials` 的 PUT 经代理返回 405），`McpGatewayAdminProxyIntegrationTest` 增加 PUT 透传断言。
  - Mock MCP Server：新增 `mcp-gateway/cmd/plugento-mock-mcp`（`PLUGENTO_MOCK_MCP_ADDR`，默认 `127.0.0.1:9200`）：`POST /mcp` 提供工具 `echo`/`get_time`/`whoami`/`add`/`slow`/`fail`/`error`/`make_artifact`（分别覆盖回显、时间、请求头与 Authorization 观察、加法、慢调用、业务失败、协议错误熔断、产物回调）；`POST /oauth/token` 模拟 OAuth 令牌端点（`client_credentials` 带任意用户参数返回 `mock-cc-<值>`，`token-exchange` 返回 `mock-ex-<subject_token 摘要>`）；`GET /healthz`；Go `cmd/plugento-mock-mcp/main_test.go` 覆盖工具清单/回显/Authorization 回显/协议错误与令牌端点。
