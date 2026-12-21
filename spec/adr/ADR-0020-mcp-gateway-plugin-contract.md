# ADR-0020 · MCP 网关接入下的插件契约（插件 = 能力接入包）

- 状态：Proposed
- 日期：2026-12-21
- 进度：2026-12-21 已先行实现第 5 条 Agent 级工具范围（`plugin_keys_json`、运行时工具过滤与 `TOOL_NOT_ALLOWED` 二次校验、管理端「可用插件」向导/卡片）；网关接入包与清单 `mcp` 字段待 MCP 网关契约后实现。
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

目标规范、字段规则、自研 MCP Server 约定与待网关确认项见 [extensions/mcp-gateway-plugin-spec.md](../extensions/mcp-gateway-plugin-spec.md)（Draft）。

## 后果

- 正面：企业系统/第三方 MCP 无需再包一层 Python 进程即可作为插件接入；凭据集中在网关；插件包只含清单与技能，便于分发与回滚；Agent 可按需绑定插件、限制工具范围；为插件目录/市场提供结构基础。
- 代价：依赖 MCP 网关可用性（网关不可用时网关型插件不可用）；需要扩展清单校验、新增网关适配 `McpHost`、数据库迁移（`plugin_keys_json`）、运行时工具过滤与二次校验、管理端 Agent 向导与卸载入口；stdio 兼容路径需保留一段时间。
- 约束：本文为 Proposed 草案，网关内部 API、凭据模型、stdout/HTTP 托管形态、产出文件回传与追踪关联（spec 草案第 10 节）定稿前不实现网关形态；实施后需同步更新 `extensions-and-slots.md`、`api.md`、`data-model.md`、`frontend/ux.md` 与 `docs/plugin-development.md`。

## 备选方案与否决原因

- 继续扩展 zip 内嵌进程形态：不通用（要求每个集成都写/打包进程）、凭据注入子进程、无法利用中心化网关的鉴权/审计/多实例能力，否决。
- 每个插件在清单里自带 MCP 地址和上游凭据直连：绕过网关，凭据分散且难以轮换/治理，否决。
- 在插件包中内置 MCP 客户端直接连第三方服务：与网关职责重复，多一套连接与凭据实现，否决。
- 不保留 stdio 兼容、一次性切换网关：存量示例插件与 zip 安装包会失效，本地开发调试成本升高，否决（改为并存并逐步迁移）。

## 参考

- 草案规范：`spec/extensions/mcp-gateway-plugin-spec.md`
- 现有实现：`backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/extension/ExtensionManager.java`、`backend/plugento-builtin-mcp/src/main/java/io/github/xiaou61/plugento/builtin/mcp/StdioMcpHost.java`、`backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/tool/ToolRegistry.java`
- 现有插件指南：`docs/plugin-development.md`
