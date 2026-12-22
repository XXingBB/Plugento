# 00 · 产品总览

> 状态：Active · 版本：`0.0.1-rc.1` · 更新：2026-12-22

## 1. 定位

**Plugento** 是面向传统企业的**插件化 Agent 工作台底座**：把企业已有系统（Excel、OA、ERP、财务、IM 等）做成可插拔扩展，业务人员在同一个工作台里用自然语言完成跨系统任务；IT/实施人员通过管理端安装插件、配置密钥与槽位、组合 Agent 与技能。

- 核心架构：**微内核 + 14 个全可替换能力槽位 + 多语言 SDK**
- 核心体验：流式对话、工具调用过程可见、写操作人工确认、文件产出可下载
- 当前阶段：`0.0.1-rc.1`（架构、POC 与核心闭环已完成，持续按 rc.N 迭代）

## 2. 目标用户与角色

| 角色 | 诉求 | 使用入口 |
| --- | --- | --- |
| 业务人员（MEMBER） | 选 Agent/技能、上传文件、一句话完成对账/整理/查询，确认写操作，下载产物 | 工作台 `/` |
| 管理员（ADMIN） | 管理扩展、槽位、模型、Agent/技能市场、成员、运行记录、用量与操作日志 | 管理端 `/admin/` |
| 插件开发者 | 按 SDK 写 MCP 工具插件或自定义槽位实现，配置进插件进程 | `plugins/`、`sdk/`、`docs/plugin-development.md` |
| 运维/实施 | 部署后端+MySQL+Redis，配置环境变量、模型代理与 OTLP 接入 | 环境变量与部署文档 |

权限边界：`AuthFilter` 对 `/api/v1/extensions`、`/api/v1/slots`、`/api/v1/llm-profiles`、`/api/v1/agent-profiles`、`/api/v1/members`、`/api/v1/admin/**` 要求 ADMIN；工作台接口仅要求登录且按用户/工作区隔离数据。

## 3. rc.1 已实现范围

1. **认证与工作区**：本地账号（BCrypt）、服务端不透明会话 + HttpOnly Cookie（滑动空闲超时/绝对有效期、登出即时吊销、CSRF 同源校验）、成员 ADMIN/MEMBER 管理。
2. **14 个槽位全契约 + 默认实现**，并提供 POLICY（严格确认）与 EXECUTOR（平台线程池）可切换替代实现；槽位绑定落 `capability_bindings`。
3. **插件与扩展生命周期**：manifest 校验、config schema、zip 安装（20MB 上限）、`.versions` 归档、版本历史与回滚、启停与卸载（多工作区安全策略）、从 MCP 网关一键生成接入包、secret 加密（AES-256-GCM）且不回显、配置以 `PLUGENTO_CONFIG_<key>` 注入插件进程、stderr 环形日志（200 行）与健康查询。
4. **多 Agent 与市场**：5 个内置 Agent 模板、5 个技能模板、三步向导创建/编辑 Agent、Agent 技能组合与可用插件范围（`plugin_keys`）、会话绑定 Agent、Agent 图标上传（PNG/JPG/WebP/GIF，1MB，公开缓存读取）、技能 CRUD。
5. **POC 与工具链**：Excel 对账插件（读表/比对/写差异表）、text-tools 示例插件、MCP stdio 与 Streamable HTTP 客户端、ToolGateway/PolicyProvider/ConfirmationGate、ArtifactCollector、文件上传与下载。
6. **管理端**：分组导航（智能体/能力接入/运行治理/组织管理），含 Agent/技能市场、模型配置、槽位绑定、插件管理、路由网关、MCP 网关、运行底座、运行记录、定时任务、用量统计、操作日志与成员管理；统一分页 `PagedTable`、操作日志中心与详情抽屉、运行详情（Trace 瀑布/事件/审计 Tabs）。
7. **审计**：登录/登录失败/logout + 所有 `@AuditAction` 写操作；脱敏请求参数与 before/after 差异；关键事件 `workspace_id=0` 全局可见。
8. **Agent 运行追踪**：`trace_runs/trace_spans/trace_events` + 独立 Trace 连接池；热路径 `TraceRecorder` → 有界队列/Redis Streams → `TraceWorker` 批量写；分级采样（默认 0.2）；OTLP HTTP JSON/Protobuf + gRPC 4317；7/30/90 天清理；管理端追踪详情与审计互链。
9. **SDK**：Java 扩展 SDK、Python/TS/Java 插件 SDK、渠道 SDK、UI SDK + `@plugento/plugin-ui`、ACP Harness 适配说明。
10. **CI 与压测**：GitHub Actions 后端测试（MySQL 8 service）、两个 Go 网关测试、前端构建、TS SDK 测试、Python/Java SDK 检查；k6 对账链路 smoke 脚本与 SLO v0 草稿（`scripts/loadtest/`）。
11. **Agent 可选运行底座（可选模块，默认关闭）**：新建/编辑 Agent 时可选择运行底座——自建（NATIVE，Plugento 内置 Harness）或外部底座（内置 Claude Code / Codex / Pi，基于 `plugento-external-agent` 模块的 ACP + Docker 云端沙箱）；外部底座自动补齐为可选底座，不占用 14 个槽位；工作台统一显示外部标签与工具卡片，管理端「运行底座」页维护镜像/命令/凭据/权限档。
12. **MCP 网关（独立 Go 服务，可选）**：统一登记远程 HTTP / 网关托管 stdio MCP Server；凭据加密、工作区凭据覆盖、OAuth Client Credentials / Token Exchange / OBO、限流熔断、健康探测、实时流转 SSE、调用日志、产物回调与 Redis 多实例共享状态；管理端经后端代理无感嵌入，并提供 Mock MCP Server 联调。
13. **模型路由网关（独立 Go 服务，可选）**：OpenAI 兼容 `/v1` 数据面，Provider/Key 池、模型路由与回退冷却、客户端虚拟 Key、请求日志、上下文窗口计量与实时流转图；管理页嵌入管理端「路由网关」。
14. **定时任务**：管理端按 Cron（UTC，6 段）创建定时触发器，到期以创建者身份向绑定会话发起 Run；多副本原子 claim、异步终态回写、会话缺失自动停用；迁移 `V20261221150000__scheduled_tasks.sql`。
15. **审计保留清理与 Trace 周期接管**：`PLUGENTO_AUDIT_LOG_RETENTION_DAYS` 可配置清理过期 `audit_logs`（默认关闭）；Redis Streams pending 消息按 `PLUGENTO_TRACE_PENDING_RECLAIM_INTERVAL_MS` 周期 `XAUTOCLAIM` 接管并重放。

## 4. 明确不在 rc.1 范围 / 后续候选

- 真实外部 ACP agent（如 goose）生产联调（已有 fake ACP agent 测试与适配说明）
- 跨用户/远程 Agent & 插件市场下载、计费、组织多租户隔离
- ClickHouse 追踪存储替换（TraceStore 接口已预留；当前只用 MySQL）
- 通道与事件触发器/执行器的深度第三方实现（企业微信/钉钉/飞书、Webhook 事件触发、容器沙箱执行器）
- 正式压测基线、SLO 拍板与前端 Playwright E2E（k6 smoke 脚本已入库）
- 管理端可视化配置采样率（当前用环境变量）
- 扩展配置注入后动态重启已有插件进程（保存配置后懒重连已实现，运行中的长连接需下次调用生效）

## 5. 核心原则

1. **微内核稳定，能力全可插拔**：内核只依赖 `kernel-api`；内置实现与第三方走同一 `SlotRegistry` 路径。
2. **进程与权限边界清晰**：工具调用统一经 ToolGateway（策略判定 → 人工确认 → 执行 → 产物登记 → 事件推送）。
3. **审计与追踪分离**：`audit_logs` 低频强一致不采样；运行追踪高频异步可采样可降级，通过 `run_id/session_id` 关联。
4. **企业级白蓝简约 UI**：所有业务页面只从 `@plugento/ui` 导入组件；玻璃拟态主题已否决，回归纯白/浅灰蓝简约风格。
5. **公开仓库零敏感信息**：凭据、密钥、真实服务器地址只存在服务器本机或被忽略本地文件；仓库只记录环境变量名与占位符。

## 6. 版本策略

- 当前版本：`0.0.1-rc.1`；后续按 `0.0.1-rc.N` 迭代。
- 文档/代码/部署保持同一提交口径；不自行发版，提交推送由用户决定发布。
