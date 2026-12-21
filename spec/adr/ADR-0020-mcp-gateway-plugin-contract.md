# ADR-0020 · MCP 网关接入下的插件契约（插件 = 能力接入包）

- 状态：Accepted（2026-12-21 用户确认设计；P0 网关、P1 接入包、P2 治理与 §8 已实现，多实例共享状态由 [ADR-0021](ADR-0021-mcp-gateway-redis-shared-state.md) 补充实现）
- 日期：2026-12-21
- 进度：2026-12-21 已实现第 5 条 Agent 级工具范围（`plugin_keys_json`、运行时工具过滤与 `TOOL_NOT_ALLOWED` 二次校验、管理端「可用插件」向导/卡片）、P0 MCP 网关 MVP（`mcp-gateway/` 服务、管理端同级「MCP 网关」菜单/代理/基础页、网关侧产物上传回调）、P1 插件接入包适配（清单 `mcp` 字段与校验、`McpGatewayClient`/`GatewayMcpToolProvider`、安装/回滚网关校验 `serverRef` 与工具白名单、插件页接入形态标签、产物回调接收端点与 `ArtifactCollector` 衔接）、卸载接口 `DELETE /api/v1/extensions/{id}` 、P2 SSE 实时流转图（网关 `/admin/api/stream` 事件流 + 管理端实时流转 SVG）、限流/熔断/健康探测、调用日志 `runId/toolCallId` 过滤、`POST /api/v1/extensions/gateway` 目录一键接入、文档示例、按 workspace 凭据覆盖（`mcp_server_workspace_credentials` + 管理端点 + 管理端弹窗）、OAuth/OBO 令牌换取（`mcp_server_oauth` + `/admin/api/servers/{ref}/oauth` + 管理端弹窗 + 数据面 `userId/userToken` 透传）与调用日志跳转运行追踪；多实例共享状态（Redis 模式）见 [ADR-0021](ADR-0021-mcp-gateway-redis-shared-state.md)。
- 相关：[extensions/mcp-gateway-plugin-spec.md](../extensions/mcp-gateway-plugin-spec.md)、[extensions/extensions-and-slots.md](../extensions/extensions-and-slots.md)、[architecture/overview.md](../architecture/overview.md)、[ADR-0001](ADR-0001-microkernel-slots-and-sdks.md)

## 背景

当前插件（`plugins/<id>/` 或 zip）是 POC 形态：必须自带可执行进程（`runtime.type=stdio`，如 Python `server.py`），由 `StdioMcpHost` 在本机拉起；上游凭据经 `PLUGENTO_CONFIG_*` 环境变量注入子进程；`ToolRegistry.listDescriptors()` 把所有已启用插件的工具全局交给模型，Agent 的 `skill_keys_json` 只是提示词；没有网关、目录、卸载与按 Agent 的工具范围。

团队计划引入**独立的 MCP 网关**作为 MCP Server 的统一入口。需要同步明确：网关接入后插件怎么编写、怎么绑定 Agent、职责边界怎么分。

## 决策

1. **拆成三层**：MCP Server（工具实现，推荐 Streamable HTTP）→ MCP 网关（登记、连接、鉴权与凭据注入、健康、调用审计）→ Plugento 插件接入包（`plugin.json` + `skills/`，通常不含代码）。Plugento 内核负责安装/启停、工具注册与过滤、确认策略、审计与产出文件。
2. **清单增补 `mcp` 对象**：`mcp.transport="gateway"` + `mcp.serverRef` + 可选工具白名单 `mcp.tools` / `timeoutSeconds`；`apiVersion` 仍为 `plugento/v1`。网关模式下禁止 `runtime` 与 `config[].type="secret"`；`mcp` 与 `runtime` 二选一。
3. **保留本地 stdio 形态**：现有 `runtime.type="stdio"` 插件与 zip 安装继续兼容（本地调试、离线单机、存量插件）；`runtime.command[0]` 为 http(s) 的预留直连写法废弃。
4. **确认决策留在 Plugento**：信任等级 + MCP annotations + `PolicyProvider` 判定不变，网关不得代为放行；工具命名仍为 `{pluginId}__{toolName}`。
5. **Agent 级工具范围**：`agent_profiles` 新增可空列 `plugin_keys_json`；`NULL` 兼容旧行为（全部已启用插件），数组仅暴露所列插件工具；运行时过滤 + `ToolGateway` 调用前二次校验（越权 `TOOL_NOT_ALLOWED`）。
6. **生命周期调整**：安装时经网关校验 `serverRef` 与白名单工具；启停只切换本地可见性；版本回滚仅回滚清单与技能；新增卸载接口 `DELETE /api/v1/extensions/{id}`（审计 `extension.uninstall`，不删除网关 server）。
7. **网关形态（已拍板）**：独立 `mcp-gateway/` Go 模块（Go 1.26 + `modernc.org/sqlite` 单二进制，参考模型路由网关）；同时支持远程 Streamable HTTP/SSE MCP 与**网关托管 stdio 子进程**（懒启动、独立 cwd、环境变量白名单、stderr 环形日志、空闲回收）。
8. **管理端入口（已拍板）**：在「能力接入」分组与「路由网关」同级新增「MCP 网关」菜单（能力 `mcp-gateway`，开关 `PLUGENTO_MCP_GATEWAY_ENABLED`），经 Java 代理 `/api/v1/admin/mcp-gateway/**` 访问并复用 Cookie ADMIN 会话与内部 Token。
9. **产出文件（已拍板）**：网关上传回调——网关收集上游产物后调用 Plugento 内部回调写入产出暂存区并返回 `{file, name}` 引用，由现有 `ArtifactCollector` 登记 `files(ARTIFACT)` 并推送 `artifact.created`。
10. **凭据（默认）**：由网关加密保管并按 workspace/租户注入，Plugento 不保存上游凭据；OAuth/OBO 作为后续增强。

目标规范、字段规则、自研 MCP Server 约定、已拍板与待细化项见 [extensions/mcp-gateway-plugin-spec.md](../extensions/mcp-gateway-plugin-spec.md)（Draft）。

## 后果

- 正面：企业系统/第三方 MCP 无需再包一层 Python 进程即可作为插件接入；凭据集中在网关；插件包只含清单与技能，便于分发与回滚；Agent 可按需绑定插件、限制工具范围；为插件目录/市场提供结构基础。
- 代价：依赖 MCP 网关可用性（网关不可用时网关型插件不可用）；需要扩展清单校验、新增网关适配 `McpHost`、数据库迁移（`plugin_keys_json`）、运行时工具过滤与二次校验、管理端 Agent 向导与卸载入口；stdio 兼容路径需保留一段时间。
- 约束：本决策已 Accepted，网关相关实现按 spec 草案第 11 节 P0→P2 推进；实施后需同步更新 `extensions-and-slots.md`、`api.md`、`data-model.md`、`frontend/ux.md` 与 `docs/plugin-development.md`。

## 备选方案与否决原因

- 继续扩展 zip 内嵌进程形态：不通用（要求每个集成都写/打包进程）、凭据注入子进程、无法利用中心化网关的鉴权/审计/多实例能力，否决。
- 每个插件在清单里自带 MCP 地址和上游凭据直连：绕过网关，凭据分散且难以轮换/治理，否决。
- 在插件包中内置 MCP 客户端直接连第三方服务：与网关职责重复，多一套连接与凭据实现，否决。
- 不保留 stdio 兼容、一次性切换网关：存量示例插件与 zip 安装包会失效，本地开发调试成本升高，否决（改为并存并逐步迁移）。

## 参考

- 草案规范：`spec/extensions/mcp-gateway-plugin-spec.md`
- 现有实现：`backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/extension/ExtensionManager.java`、`backend/plugento-builtin-mcp/src/main/java/io/github/xiaou61/plugento/builtin/mcp/StdioMcpHost.java`、`backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/tool/ToolRegistry.java`
- 现有插件指南：`docs/plugin-development.md`
