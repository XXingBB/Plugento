# 04 · 前端与用户体验

> 状态：Active · 版本：`0.0.1-rc.1` · 更新：2026-12-21

## 1. 设计方向

- **简约白蓝企业风**：纯白卡片 + `#f5f7fb` 浅灰蓝画布 + 细边框（`#e2e8f0`）+ 克制的轻阴影，主色 `#2563eb`；不使用毛玻璃/渐变叠层。
- **少自研、多复用开源**：业务页面只用 `@plugento/ui` 导出的组件，底层为 Ant Design 6、Ant Design X 2（对话类）、ProComponents 3（ProTable/ProForm/ProLayout 等）；自研仅在通用库缺口处（`PagedTable`、`AgentIcon`、主题 token）。
- **组件库即产品资产**：`@plugento/ui` 是团队自己维护的组件库入口，所有应用禁止直接依赖 antd/ant-design-x/pro-components，统一由它二次导出。
- **中文优先**：管理端分组、槽位、审计动作、错误提示均为中文；AntD/X locale 统一 zh_CN。

## 2. `@plugento/ui` 设计令牌

令牌集中在 `frontend/packages/ui/src/theme.tsx`（`plugentoTheme` + `PlugentoProvider`），全局样式变量在 `frontend/packages/ui/styles/base.css`。

| 类别 | 令牌 |
| --- | --- |
| 主色/状态 | primary `#2563eb`、success `#16a34a`、warning `#d97706`、error `#dc2626` |
| 背景 | base/container `#ffffff`、layout `#f5f7fb`、fillAlter `#f8fafc`、fillSecondary `#f1f5f9` |
| 文字 | 主 `#0f172a`、次 `#475569`、辅助 `#64748b` |
| 边框 | `#e2e8f0`、次级/分割线 `#eef2f7` |
| 圆角 | 基础 10、大 14、小 8 |
| 阴影 | `0 1px 2px rgba(16,24,40,.04), 0 4px 12px rgba(16,24,40,.04)` |
| 字体 | `'Inter','PingFang SC','Microsoft YaHei','Segoe UI',system-ui,...`，14px |
| 控件高度 | 36；顶栏 64 |
| 导航 | 悬浮 `#f5f8ff`/`#1d4ed8`；选中 `#eef4ff`/`#1d4ed8`；分组标题 12px `#94a3b8` |

组件级调整（Layout/Menu/Table/Card/Modal/Drawer/Button/Input/Select/Tabs/Pagination/Message）同文件维护；修改主题只改这里，不在业务页面写样式覆盖。

### 2.1 通用组件

- **`PagedTable`**：基于 `ProTable`，默认每页 10、可选 10/20/50、显示总数（`共 N 条`）、快速跳页；所有管理端列表页必须使用。导出 `DEFAULT_PAGE_SIZE`、`PAGE_SIZE_OPTIONS`。
- **`LoginShell`**：系统工作台与管理端共用的登录页外壳（白蓝分栏企业风）：左侧深蓝渐变品牌区（品牌 mark、胶囊标语、主标题/说明、能力特性列表、底部流动 SVG 路径动画与脚注），右侧浅色表单区（白色登录卡 + 品牌 mark + 标题/副标题 + 表单插槽 + 版权行）；支持 `features`、动态插槽与 `<900px` 单列响应式、`prefers-reduced-motion` 关闭动画。
- **`AgentIcon`**：`icon` 为 `/...`、`http(s)://...` 时渲染图片（`<img>` 裁剪圆角），否则按 emoji/文本渲染，空值回退 `🤖`；尺寸通过 `size` 控制。
- **`PlugentoProvider`**：包裹 `XProvider(theme, locale)` 与 AntD `App`。
- **站点图标（favicon）**：`web` / `admin` / `gateway` 三个前端应用在 `public/` 下各放一套相同图标并在 `index.html` 引用——`favicon.svg`（蓝渐变圆角方块 `#0b2a6f → #1746b8 → #2563eb` + 白色 P 字母标，与 `LoginShell` 品牌 mark 一致）、`favicon.ico`（16/32/48 回退）、`apple-touch-icon.png`（180 满版方形）；admin 构建后引用 `/admin/favicon.*`，gateway 图标随 `gateway/internal/web/dist` 内嵌进路由网关静态资源。
- 其他从开源库二次导出：`Layout/Menu/Table/Form/Modal/Drawer/Tabs/Timeline/Upload/...`、`Bubble/Conversations/Sender/Welcome/ThoughtChain/Attachments/Prompts`、`ProTable/ModalForm/ProForm*/ProCard/PageContainer/QueryFilter/ProLayout`、全部 `@ant-design/icons`。
- 图标上传后端接口：`POST /api/v1/agent-profiles/icon`，返回 `/api/v1/agent-icons/<uuid>.<ext>` 公开 URL。

## 3. 包结构

```
frontend/
  pnpm-workspace.yaml
  package.json
  apps/web      → @plugento/web     工作台（Vite）
  apps/admin    → @plugento/admin   管理端（Vite）
  apps/gateway  → @plugento/gateway-ui 模型路由网关管理端（Vite，产物输出到 gateway/internal/web/dist）
  packages/core → @plugento/core    apiRequest / apiLogin / uploadForm / streamSse / 类型（Cookie 会话，无 Token 存取）
  packages/ui   → @plugento/ui      组件库与主题
  packages/plugin-ui → @plugento/plugin-ui iframe 插件 UI 宿主
```

- 构建/校验：`cd frontend && pnpm -r build`（各包 `tsc` + Vite build）。
- 开发代理：Vite dev server 将 `/api` 代理到后端（默认本地 `http://localhost:8080`，可用环境变量覆盖）；生产由 nginx 同源反代，无需配置 API 基地址。
- 会话：浏览器不保存任何 Token（并清理旧版 `plugento.accessToken` localStorage 残留）；`apiRequest` / `uploadForm` / `streamSse` / 下载均使用 `credentials: 'same-origin'` 自动携带 HttpOnly Cookie；页面加载调用 `/api/v1/auth/me` 恢复登录态，401 回到登录页；退出调用 `/api/v1/auth/logout` 吊销会话并清 Cookie。

## 4. 工作台（`apps/web`）

单页三栏/两区结构（`App.tsx`）：

1. **左侧栏（默认 264px，可拖拽 200–480px）**（Hermes 风格按 Agent 分组）：顶部品牌 + 退出、全宽「新会话」按钮（使用当前选中的 Agent）；下方 `Agents` 列表按 Agent 分组：每个 Agent 是一张卡片（`AgentIcon`、名称、外部标签、`N 个对话`、该 Agent 下新建会话的 `+` 按钮、展开/收起箭头），当前 Agent 卡片蓝底高亮；卡片下方缩进展示该 Agent 的会话行（小圆点、标题单行省略、相对时间 `刚刚 / N分钟前 / N小时前 / N天前 / MM-DD`），当前会话浅蓝高亮；点击 Agent 卡片切换新会话目标 Agent；底部为用户信息卡（姓名 · 角色）。会话一次请求 `page=1&size=100` 后按 `agentProfileId` 分组，侧栏不再分页；没有 Agent 归属的会话归入「其他对话」组。
2. **顶栏**：当前会话标题；当前 Agent 的图标/名称/分类/绑定技能；右侧运行状态徽标（运行中/就绪）。
3. **聊天主区**：空状态 `Welcome`；消息 `Bubble`、流式增量；工具卡片 `ThoughtChain`（办公模式显示中文步骤名 + 「数据改动：…」摘要，不展示原始 JSON；编码模式显示原始工具名 + `<details>` 参数 JSON）；确认卡（工具名/参数/同意或拒绝按钮，调用 `POST /runs/{id}/confirm`）；输入区 `Sender` + 技能可勾选标签（选中一个，可取消）+ 附件上传列表 + 发送/取消运行；聊天主区可拖拽文件（`dragenter/dragover/drop`，显示「松开鼠标，上传附件」遮罩）上传。
4. **产物/文件区（默认 292px，可拖拽 200–560px，窄屏 <960px 隐藏）**：上传附件、Agent 生成的 Artifacts，可下载（`GET /files/{id}/content`）。

三栏可拖拽：左侧栏与聊天主区之间、聊天主区与产物区之间各有一条 `role="separator"` 分隔条，pointer 拖拽实时改宽、键盘 ←/→ 以 16px 步进、双击恢复默认；拖拽时保证中栏 ≥360px，宽度写入 `localStorage` 的 `plugento.workbench.leftPaneWidth` / `plugento.workbench.rightPaneWidth`（下次打开恢复）。

工作模式：顶栏 `Segmented`「办公模式」（默认）/「编码模式」切换写入 `localStorage` 的 `plugento.workbench.workMode`；办公模式把工具调用折叠为业务可懂的「数据改动：已生成文件「xxx」」等摘要（不暴露原始参数 JSON），编码模式保留 Codex 式原始工具名 + 可展开参数块。

办公模式的内置摘要只对完整 `BUILTIN_TOOL_TITLES` 白名单生效（`excel__*` / `excel-gateway__*` / `report-tools__format_summary` / `mock-erp__make_artifact`）；非白名单工具（含 `custom-tools__write_result` 等同名后缀碰撞）保留原始 `toolName` + 参数项名摘要，不得冒用内置步骤名。

交互流程：登录 → 加载 `/agents`、`/skills`、最近 100 条会话并按 Agent 分组 → 新建或打开会话 → 输入/选技能/传附件 → `POST /sessions/{id}/runs` → 订阅 `GET /runs/{id}/events` SSE，按事件类型更新消息、工具卡片、确认卡、产物 → `run.finished` 结束并刷新会话列表。确认卡使用严格策略时必现，未确认前 Run 停留 `WAITING_CONFIRMATION`。

运行底座：Agent 卡片对 `runtimeKind !== 'NATIVE'` 的 Agent 显示「外部」标签；新建会话始终发送 `agentProfileId`（顶部「新会话」用当前 Agent，卡片上的 `+` 直接在该 Agent 下创建）；顶栏展示 `外部 Agent · 底座：<runtimeKind>`，隐藏技能标签并提示由 Docker 云端沙箱独立执行；流式回复与 ACP 工具卡片复用同一消息流/执行过程组件。

## 5. 管理端（`apps/admin`）

### 5.1 布局与导航

自建侧栏 + 顶栏布局（`Layout.Sider` 白底、`Layout.Header` 64px）；侧栏菜单**按业务域分组**（`MENU_ITEMS`）：

| 分组 | 页面 key | 中文名 |
| --- | --- | --- |
| 智能体 | `agents` | Agent 市场 |
| 智能体 | `skills` | 技能市场 |
| 能力接入 | `models` | 模型配置 |
| 能力接入 | `slots` | 槽位绑定 |
| 能力接入 | `extensions` | 插件管理 |
| 运行治理 | `runs` | 运行记录 |
| 运行治理 | `scheduled` | 定时任务 |
| 运行治理 | `usage` | 用量统计 |
| 运行治理 | `logs` | 操作日志 |
| 组织管理 | `members` | 成员管理 |
| 能力接入（条件显示） | `gateway` | 路由网关（仅当能力清单含 `model-gateway` 时出现在导航中；页面复用 `@plugento/gateway-admin`） |
| 能力接入（条件显示） | `mcp-gateway` | MCP 网关（仅当能力清单含 `mcp-gateway` 时出现在导航中，与路由网关同级） |
| 能力接入（条件显示） | `external` | 运行底座（仅当外部 Agent 模块开启时出现在导航中） |

顶部展示当前页面标题/说明、管理员身份与退出；未登录展示 `LoginShell`（左侧品牌与控制台能力介绍、右侧管理员登录表单）。顶栏内容与页面主体同宽居中（`max-width: 1480px`，左右 24px 内边距）；主体背景 `#f5f7fb`，页面统一采用白底面板/卡片。

### 5.2 页面清单

| 页面 | 核心内容 | 组件要点 |
| --- | --- | --- |
| Agent 市场 | 工作区 Agent 卡片网格（默认/分类标签、描述、技能组合、可用插件标签、提示词预览、编辑/设为默认/删除）；5 个官方模板卡片安装；新建/编辑为右侧抽屉三步向导：①基本信息（图标 emoji 或上传图片、名称、分类、运行底座、简介）→ ②能力配置（绑定技能多选、可用插件多选、系统提示词；外部底座仅提示说明）→ ③确认发布（信息摘要含可用插件、设为默认/启用），分步校验、可返回上一步 | `SectionHead` 区块标题 + 计数胶囊、`AgentIcon`、等高 `Card` 网格（底部操作对齐）、`Drawer` + `Steps` 分步表单、Upload 图标（≤1MB，magic 校验） |
| 技能市场 | 工作区技能卡片（插件/自定义、启停、Key、说明与提示词预览、编辑/删除或只读提示）+ 统一分页条；5 个技能模板卡片（已安装/可安装、一键安装） | `SectionHead`、等高卡片网格、`plugento-card-pagination` 分页条（总数 + 每页条数 + 分页器）、`ModalForm` |
| 模型配置 | 模型分页、新增/编辑/删除、默认标识、上下文窗口（tokens，默认 128000）、`hasApiKey`（密钥不回显）；新增/编辑模型弹窗的「模型」字段右侧有「获取模型」按钮：按当前 Base URL + API Key 调用后端 `POST /api/v1/llm-profiles/models`，在弹窗中搜索/点选模型并回填 | `ListPanel`（标题/提示/右侧「新增模型」）+ `PagedTable` + `ModalForm` + `LlmModelPickerField`（`ProFormDependency` + 选择弹窗）+ `ProFormDigit`（上下文窗口） |
| 槽位绑定 | 14 个槽位按作用域分 2 组卡片展示：**Agent 运行能力**（HARNESS / CONTEXT / POLICY / TRIGGER，作用于自建 NATIVE Agent 的运行链路）与**平台基础设施**（MODEL_PROVIDER / TOOL_PROVIDER / MCP_HOST / CHANNEL / EXECUTOR / FILE_STORAGE / IDENTITY / EXTENSION_SOURCE / UI / TELEMETRY，全平台共用）；卡片显示说明、当前实现与「可切换 / 仅内置实现」标签，仅登记多个实现的槽位显示可点击的「切换为」选项按钮（当前项高亮禁用），单实现槽位只读；顶部提示切换对全平台生效、重启恢复默认实现，Agent 级配置在「Agent 市场」维护 | `SectionHead` 分组标题 + 作用域说明、等高 `Card`、可点击选项按钮（不使用拖拽） |
| 插件管理 | 仅展示**工具插件**（`kind=TOOL_PLUGIN` 且非 builtin）；卡片网格显示图标、名称、版本、启停状态、简介、接入方式标签（`网关接入 · serverRef` / `本地进程`）、可信等级中文标签（官方内置 / 已验证 / 社区）；卡片操作：配置 / 日志 / 版本 / 卸载（仅 `removable`）与启用 / 停用；右上「从 MCP 网关接入」（能力 `mcp-gateway` 时显示：选择网关 Server / 开放工具 / 可信等级自动生成并安装清单）与「上传插件包 zip」（≤20MB）；无插件时显示空态 | `SectionHead`（计数胶囊 + 说明）+ 等高 `Card` 网格（`plugento-market-card`）、Upload、Modal + Form、配置 Modal、日志 Drawer、版本历史 Modal |
| 运行记录 | 运行分页（状态、Token 右对齐、时间、错误、详情）；详情 820px 抽屉三 Tabs：**步骤**（瀑布图 + 时间线，含耗时/状态/摘要）、**事件**、**审计日志**；可从审计再跳到运行追踪 | `ListPanel` + `PagedTable` + Drawer、Tabs、Timeline、瀑布条 |
| 定时任务 | 定时触发器分页：名称、会话、cron 表达式、状态、下次执行、上次执行、错误；新建/编辑弹窗（名称、会话 ID、cron 表达式、提示词、启用）与启停/删除 | `ListPanel` + `PagedTable` + `ModalForm` |
| 用量统计 | 顶部 4 个统计卡（模型调用次数、Prompt Tokens、Completion Tokens、平均耗时 ms，千分位格式化，图标 + 24px 数值）；明细分页（Token 列右对齐） | `plugento-stat-grid`/`plugento-stat-card`、`ListPanel` + `PagedTable` |
| 操作日志 | 统一审计分页：动作中文筛选、关键字、成功/失败、重置筛选；列含时间/操作人/动作/目标/请求/结果/IP/错误信息/详情；**查看**详情抽屉（请求 JSON 脱敏、变更前后 diff、错误、UA）；审计详情中可“查看运行追踪”互链 | `ListPanel`（`filters` 行内筛选）+ `PagedTable`（长文本省略 + tooltip）+ Drawer、Descriptions、`<pre>` |
| 成员管理 | 成员分页、新增（用户名/密码≥8/显示名/角色）、移除 | `ListPanel`（右侧「新增成员」）+ `PagedTable` + `ModalForm` |
| 路由网关（条件显示） | 能力清单含 `model-gateway` 时可见：顶部内部子导航（流转图 / Provider 与 Key / 模型路由 / 客户端 Key / 请求日志）+ 对应页面；无独立登录，复用 Plugento 管理端 JWT，经 `/api/v1/admin/gateway/**` 代理到内网 Go 网关 | `@plugento/gateway-admin` 的 `GatewayAdminPanel` + `GatewayClientProvider`（`baseUrl=/api/v1/admin/gateway`）；菜单显隐由 `GET /api/v1/capabilities` 的 `model-gateway` 能力决定 |
| MCP 网关（条件显示） | 能力清单含 `mcp-gateway` 时可见：顶部「实时流转」SVG（Plugento Agent → MCP 网关 → MCP Server 节点，进行中/成功/失败三色流动虚线与光点，完成/失败保留 9s；Server 节点显示调用中/完成耗时/产物数/失败原因；SSE 断线重连）+ MCP Server 卡片网格（名称/transport/serverRef、URL 或命令、超时、工具标签、密钥 key、最近错误、启停状态；操作：查看工具（N）/刷新工具/工作区凭据/OAuth-OBO/编辑/删除；卡片显示「熔断中」「OAuth · flow」标签；「工作区凭据」弹窗保存/清除工作区密钥覆盖；「OAuth/OBO」弹窗配置流量模式（client_credentials/token_exchange/obo）、Token URL、Client ID/Secret、Scope/Audience 与 obo 用户 ID 参数；「查看工具」抽屉按工具展示名称、只读/写操作/破坏性标签、描述与可展开入参 Schema，每个工具带「试调用」弹窗（JSON 参数 + 可选工作区 ID / 用户 ID / 用户令牌 userToken，展示成功/工具错误/请求失败、返回内容、structuredContent 与产物））+「登记 MCP Server」弹窗（http：URL/请求头/密钥请求头；stdio：命令每行一个参数/工作目录/环境变量/密钥环境变量；超时/启用；secret 只写不回显）+ 工具调用日志分页（时间/Server/工具/状态/耗时/运行 + 「追踪」跳转 Plugento 运行记录详情/错误，支持按 runId/toolCallId 筛选，随调用完成自动刷新）；无独立登录，经 `/api/v1/admin/mcp-gateway/**` 代理到内网 Go MCP 网关（`/stream` SSE 透传） | `SectionHead`、`plugento-market-card` 卡片网格、Modal + Form、`PagedTable`；菜单显隐由 `GET /api/v1/capabilities` 的 `mcp-gateway` 能力决定 |
| 运行底座（条件显示） | 模块开启时可见：运行底座分页（名称/Key、协议与沙箱、权限档、命令/镜像、状态、编辑/删除）；新增/编辑底座弹窗（底座 Key/名称/图标/分类/简介/Docker 容器内启动命令/Docker 镜像/权限档/env/secretEnv/启用） | `ListPanel` + `PagedTable` + `ModalForm`；菜单显隐由 `GET /api/v1/capabilities` 的 `external-agents` 能力决定；仅能力存在时加载运行底座与 `/status` |

### 5.3 统一版式规范（管理端）

- **列表页**：统一使用 `ListPanel` 白底面板（圆角 14px、细边框、轻阴影），面板头部左侧为标题 + 12px 说明，右侧为主操作按钮（新增/安装/上传）；需要筛选时使用面板内 `.plugento-list-filters` 行；表格使用 `PagedTable` 并隐藏自带工具栏（不传 `headerTitle`/`toolBarRender`），避免页面标题与表头重复。
- **表格**：表头 12px 灰色加粗、正文 13px；操作列统一为 `size="small" type="link"` 按钮；长 ID/URL/路径/错误信息单行省略并带 tooltip；数量列右对齐并千分位显示；固定合理列宽并配置 `scroll.x` 防挤压。
- **卡片页（Agent/技能市场）**：用 `SectionHead` 统一区块标题、说明与操作；卡片网格 `Row gutter=[16,16] align="stretch"`，卡片 `height:100%` 且内部 flex 纵向布局，描述/技能/提示词区固定最小高度，操作按钮通过 `margin-top:auto` 底部对齐，保证同排卡片等高、按钮齐平。
- **用量统计**：统计卡 4 列网格（≤1100px 两列、≤640px 单列），图标底色 `#eff4ff`、主色 `#2563eb`，数值 24px tabular-nums。
- **空态**：列表空态沿用 AntD Table Empty；卡片页空态使用虚线边框 `plugento-empty-card`。

### 5.4 列表分页统一要求

- 所有列表接口返回 `PageResult{items,total,page,size}`；所有列表页使用 `PagedTable` 或分页器，禁止一次性加载全量。
- 默认 `page=1,size=10`，`size` 上限 100；前端 `PAGE_SIZE_OPTIONS=[10,20,50]`。
- 搜索/筛选变化回到第 1 页；删除最后一页最后一条后回退页码。

## 6. `plugin-ui` 宿主

`frontend/packages/plugin-ui` 提供 `PluginFrame`：以沙箱 iframe 加载插件 UI（`sandbox="allow-scripts"`），通过 `postMessage` 实现 `plugin-ui/v1` 握手、主题变量下发与事件订阅；校验消息 `source`、`origin` 与协议版本，不向 iframe 暴露宿主 token。

## 7. 可访问性与细节约定

- 所有图片（`AgentIcon`）带空 `alt` 作装饰；按钮均有中文文本或 Tooltip；表单错误就地提示。
- 确认卡、运行中状态、错误提示必须有清晰文本，不仅依赖颜色。
- 长内容（工具参数、审计 JSON、事件 payload）使用等宽字体并单行省略/滚动，抽屉可滚动。
- 空状态使用 `Empty`/`Welcome`；加载态使用 `Spin`/`Skeleton`；危险操作使用 `Popconfirm`。

## 8. 模型路由网关管理端（`@plugento/gateway-admin` 共享包，嵌入 `apps/admin`）

网关管理页面抽到 `frontend/packages/gateway-admin`（只从 `@plugento/ui` 导入组件，白蓝企业风），由 `GatewayClientProvider` 提供 `GatewayClient`（可配置 API 基地址与 Token 获取函数）：

- **嵌入 Plugento 管理端（生产形态）**：`apps/admin` 的「路由网关」菜单渲染 `GatewayAdminPanel`（内部子标签：流转图 / Provider 与 Key / 模型路由 / 客户端 Key / 请求日志），`baseUrl=/api/v1/admin/gateway`、`getToken=() => ''`（同源 Cookie 自动携带）；无独立登录页/Admin Token 输入，SSE 经 Java 后端代理透传；401 时清除登录态回到系统登录页。
- **独立模式（开发/可选）**：`apps/gateway` 使用同一共享包 + 自己的登录壳（Admin Token 存 `localStorage`）与 224px 侧栏；生产 8042 反代只暴露 `/v1/*` 与 `/healthz`，不再对公网开放独立管理页。
- **流转图**：顶部 5 张统计卡（总请求 / 改道 / 活跃请求 / Prompt Tokens / Completion Tokens）；中间 SVG 流转画布展示三列节点：客户端（Plugento Agent / 外部运行底座 / OpenAI 客户端）→ 中央 `plugento-gateway` 节点 → 右侧最多 4 个 Provider 卡片；连接线为贝塞尔路径，请求进行中时客户端到网关、网关到 Provider 的路径以虚线流动 + `<animateMotion>` 光点动画（阶段色：开始浅蓝 / 选路靛蓝 / 流式蓝 / 完成绿 / 失败红），网关节点与当前节点高亮/脉冲；Provider 卡片显示 Key 数量或当前请求的 `生成中·首字` / `耗时·tok/s` / `失败原因`；下方「最近请求是怎么路由的」实时列表（SSE 推送进行中请求 + 最近日志），展示决策链、耗时、首字、速度、tokens、缓存命中与改道次数，点击打开详情抽屉。SSE 通过 `fetch` 读取 `GatewayClient.streamUrl`（带鉴权 header），断线 2.5s 重连，事件完成 9 秒后从动画列表移除。
- **流转图**：顶部 5 张统计卡（总请求 / 改道 / 活跃请求 / Prompt Tokens / Completion Tokens）；中间 SVG 流转画布展示三列节点：客户端（Plugento Agent / 外部运行底座 / OpenAI 客户端）→ 中央 `plugento-gateway` 节点 → 右侧最多 4 个 Provider 卡片；连接线为贝塞尔路径，请求进行中时客户端到网关、网关到 Provider 的路径以虚线流动 + `<animateMotion>` 光点动画（阶段色：开始浅蓝 / 选路靛蓝 / 流式蓝 / 完成绿 / 失败红），网关节点与当前节点高亮/脉冲；Provider 卡片显示 Key 数量或当前请求的 `生成中·首字` / `耗时·tok/s` / `失败原因`；下方「最近请求是怎么路由的」实时列表（SSE 推送进行中请求 + 最近日志），展示决策链、耗时、首字、速度、tokens、缓存命中与改道次数，点击打开详情抽屉。SSE 通过 `fetch` 读取 `/admin/api/stream`（带 Authorization header），断线 2.5s 重连，事件完成 9 秒后从动画列表移除。
- **Provider 与 Key**：每个 Provider 一张白底面板（名称/类型/启停/超时/Base URL + 操作按钮），内嵌 Key 表格（名称、脱敏前缀、权重、启用/冷却状态及 lastError Tooltip、编辑/删除）；Provider 弹窗字段：名称、Base URL、类型（openai / anthropic 预留）、超时秒数、启用；Key 弹窗字段：名称、API Key（编辑时留空保持）、权重、启用。
- **模型路由**：表格展示模型别名、上下文窗口、按优先级排列的路由标签（`P{priority} · Provider → 上游模型`）、启用状态；编辑弹窗含别名、上下文窗口数字输入、启用 Switch 与动态 `Form.List` 路由行（Provider 下拉 / 上游模型 / 优先级 / 权重 / 启用 / 移除 / 添加路由）。
- **客户端 Key**：列表展示名称、Key 前缀、允许模型（空 = 全部模型）、状态、创建时间；签发后顶部蓝底提示只在本次展示一次明文 Key（可复制），编辑不可改明文 Key。
- **请求日志**：状态筛选 + 按模型搜索 + 分页（10/20/50 + 快速跳转）；表格列：时间、客户端、请求模型、路由结果、状态、耗时/首字、Prompt+Completion Tokens 与缓存、改道、查看；详情抽屉 `RequestDetailContent` 展示完整元信息、错误、路由轨迹（每次尝试的 Provider/Key/上游模型/outcome/HTTP 状态/耗时/错误）以及 `ContextBreakdownCard`：已用/上下文窗口大数字与占比、提示词缓存命中率与绿色进度条、按类别着色的上下文分块（系统提示词紫、工具定义青、文件/图片绿、工具结果橙、对话轮次蓝、剩余空间灰色虚线）及各块 token 占比。

## 9. 历史

- 曾实现“玻璃拟态”主题（提交 `f9195788`），实际评审后被否；在 `08bf4117` 整体替换为当前白蓝企业风。[ADR-0003](../adr/ADR-0003-clean-white-blue-enterprise-ui.md)
