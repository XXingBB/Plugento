# 10 · MCP 网关接入下的插件规范（草案）

> 状态：Draft（部分实现：§8 Agent 级工具范围已于 2026-12-21 实现；其余待 MCP 网关契约确定后转为 Active） · 版本：`0.0.1-rc.1` · 更新：2026-12-21
> 相关：[extensions-and-slots.md](extensions-and-slots.md)、[architecture/overview.md](../architecture/overview.md)、[api/api.md](../api/api.md)、[ADR-0020](../adr/ADR-0020-mcp-gateway-plugin-contract.md)

## 0. 草案边界

- 本文描述**引入独立 MCP 网关之后**，Plugento 插件如何编写、安装、暴露工具与绑定到 Agent 的目标规范。
- 当前已实现形态仍以 [extensions-and-slots.md](extensions-and-slots.md) 为准：`plugin.json` + `runtime.type=stdio` 本地 MCP 进程，zip 安装 / 目录加载。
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

**边界规则（必须保持）**

- **确认决策留在 Plugento 内核**：是否弹确认卡由 `trustLevel` + MCP `annotations.readOnlyHint/destructiveHint` + `PolicyProvider` 决定，网关不得代为放行。
- **上游凭据只归网关**：网关模式下插件清单和 Plugento 数据库都不保存上游系统密钥（stdio 兼容模式例外）。
- **工具对外命名不变**：仍是 `{pluginId}__{toolName}`，模型、确认卡、追踪、审计不感知网关。

## 3. 两种插件形态

| 形态 | 清单标志 | 运行位置 | 适用场景 | 状态 |
| --- | --- | --- | --- | --- |
| 网关接入（生产默认） | `mcp.transport = "gateway"` + `mcp.serverRef` | 网关登记的 MCP Server（远程或网关托管） | 企业系统接入、第三方 MCP、自研 HTTP MCP | 本草案，待实现 |
| 本地 stdio（兼容/开发） | 顶层 `runtime.type = "stdio"`（现有格式） | Plugento 主机上的子进程，由 `StdioMcpHost` 拉起 | 本地开发调试、离线单机、存量插件 | 已实现 |

- 同一插件**不得同时声明 `mcp` 与 `runtime`**（校验拒绝）；`kind=tool-plugin` 必须二选一。
- 现有 `runtime.command[0]` 填 `http(s)://` 直连的预留写法**不再作为正式形态**；有网关后统一用 `mcp.transport="gateway"`，该写法在网关就绪后废弃。
- `kind` 仍支持 `tool-plugin` 以外的平台扩展类型（harness、policy 等）；这些类型继续走本地扩展/槽位机制，不在本文网关插件范围内。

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

## 6. 产出文件（草案，待网关契约）

- **stdio 模式**：沿用 `PLUGENTO_ARTIFACT_DIR` + `structuredContent.artifacts[{file, name}]`，内核校验不逃出产出目录后登记 `files(kind=ARTIFACT)` 并推送 `artifact.created`。
- **网关模式**：远端工具无法直接写 Plugento 本机目录。建议契约：
  - 工具结果通过 MCP resource link 或 `structuredContent.artifacts[{name, downloadUrl}]` 返回**短时有效**的下载引用；
  - Plugento 校验来源（网关域名/签名）、文件类型与大小上限后下载，登记为 `files(ARTIFACT)` 并推送 `artifact.created`；
  - 长期凭据不得出现在下载链接或日志里。
- 网关契约定稿前，网关模式插件不承诺产出文件能力（工具可正常返回文本与 `structuredContent`）。

## 7. 凭据与配置

| 模式 | 配置（非敏感） | 上游凭据 | 注入方式 |
| --- | --- | --- | --- |
| 网关接入 | `plugin.json` 的 `config[]`，管理端按现有表单渲染并保存 | 保存在网关的 server 配置中（按工作区/租户） | 网关转发调用时注入；Plugento 不保存、不记录 |
| 本地 stdio | 同现有 | 清单 `config[]` 的 `secret` 字段，Plugento `SecretBox` 加密 | 以 `PLUGENTO_CONFIG_<key>` 环境变量注入子进程（现状） |

- 网关模式保存配置后触发工具清单缓存失效并重置对应 provider；不重建远端进程（网关托管）。
- 审计：Plugento 侧继续通过现有确认链路、运行追踪与操作审计记录工具调用；网关侧重连接与上游调用日志；两边通过 `runId`/`toolCallId` 关联（待网关支持，见第 10 节）。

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
- **卸载（新增）**：`DELETE /api/v1/extensions/{id}`，仅允许非内置、非目录扫描加载的插件（即管理端安装或网关接入的插件）；移除安装记录与版本归档、从 `ToolRegistry` 注销、审计动作 `extension.uninstall`；不删除网关中的 MCP Server。
- **兼容**：存量 zip/stdio 插件继续可用；管理端插件页（ADR-0019）的卡片结构不变，仅增加接入形态标签与网关状态。

## 10. 网关对接契约（待网关确认的清单）

以下问题定稿后回填本文并转为 Active：

1. **内部 API**：网关对外/对内暴露的登记、server 列表、工具列表、工具调用端点、鉴权方式（建议环境变量名 `PLUGENTO_MCP_GATEWAY_URL`、`PLUGENTO_MCP_GATEWAY_TOKEN`，只放部署环境，不入库）与错误码格式。
2. **传输托管**：网关是否托管 stdio MCP Server（需要进程/容器沙箱），还是只代理远程 Streamable HTTP / SSE MCP。
3. **凭据模型**：上游凭据保存在网关的 server 级还是 workspace 级；是否支持 OAuth / OBO 换取用户级令牌；租户/用户上下文如何随调用传递。
4. **产出文件**：网关是否提供短时下载链接或上传回调；大小与类型限制；如何校验来源。
5. **工具清单变更**：`notifications/tools/list_changed` 是否透传；刷新与缓存 TTL 策略。
6. **调用追踪关联**：网关是否接收/返回 `runId`、`toolCallId`、`workspaceId`，用于两边日志对齐。
7. **多租户隔离**：网关是否感知 workspace；不同工作区使用同一份 server 登记还是独立配置。
8. **超时/重试/限流**：默认真实超时、重试策略与限流归属（建议网关负责连接级重试，业务级重试由工具自身幂等保证）。

## 11. 实施顺序建议（草案）

1. 网关 MVP 与内部契约定稿 → 回填第 10 节，本文转 Active；
2. Plugento 新增 `GatewayMcpHost`（实现 `McpHost`/`ToolProvider` 适配，经网关拉取工具与调用），保留 `StdioMcpHost` 作为 `MCP_HOST` 的默认/兼容实现；
3. 扩展清单校验支持 `mcp` 字段、安装时网关侧校验、插件卡片展示接入形态；
4. ~~迁移与接口：`agent_profiles.plugin_keys_json`、运行时工具过滤 + `TOOL_NOT_ALLOWED` 二次校验、Agent 向导「可用插件」多选~~ 已于 2026-12-21 实现（`V20261221100000__agent_plugin_keys.sql`、`AgentProfileService`、`ChatService`、`ToolGatewayImpl`、管理端 Agent 向导/卡片）；`skills[].tools` 随网关清单实现；
5. 新增卸载接口与管理端入口，更新 [docs/plugin-development.md](../../docs/plugin-development.md)、示例清单（excel 的网关版）与测试。
