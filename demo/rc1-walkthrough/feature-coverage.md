# 功能覆盖对照 · 0.0.1-rc.1 演示副本

| 能力 | 本次演示中的用法 | 证据 |
| --- | --- | --- |
| 认证 / 成员与工作区 | 新增 MEMBER 成员 finance01，并用其登录工作台 | 03-members / 14-workbench-home |
| 技能市场与自定义技能 | 创建「供应商月度对账」技能并绑定 Agent | 04-skills / 12-agent-wizard-step2 |
| 模型配置 / 上下文窗口 / 密钥不回显 | 新增默认模型配置（128K，API Key 只写不回显，Base URL 指向路由网关） | 05-models |
| 14 个槽位可插拔 | 展示 14 槽位分组并切换/回切 POLICY | 06-slots / 06-slots-switch |
| 模型路由网关 | 聊天与定时任务流量经网关转发，查看实时流转、请求日志与上下文计量 | 25-gateway-flow-after / 25-gateway-request-detail |
| MCP 网关 | mock-mcp 8 工具、单工具试调用 add=42、工作区凭据 whoami 注入、OAuth/OBO 弹窗、调用日志、产物回调 | 08-mcp-* / 26-mcp-gateway-after |
| 插件生命周期 | zip 上传安装、secret 配置、升级/回滚、日志、启停、卸载；从 MCP 网关一键接入 mock-erp | 09-ext-* / 10-ext-* / 27-ext-* |
| 多 Agent + 三步向导 + 图标上传 + 插件范围 | 创建月末对账专员与外部底座助手，插件范围限定 4 个插件 | 12-agent-wizard-* / 12-agents-list |
| 工作台流式 / 工具 / 确认 / 文件 / 产物 | 上传两份 Excel，工具可见，写操作两次确认，产物下载并校验 3 条差异 | 15 / 16 / 17 / 18 / artifacts |
| 信任等级策略 | community 插件 text-tools 只读工具也强制确认 | 19-community-confirm-clean / 19-community-done-clean |
| 定时任务 | cron 每 30 秒触发 Run#27 COMPLETED，随后停用 | 21-scheduled-fired |
| 运行追踪 / Trace / 事件 / 审计关联 | Run#23 详情：9 步骤瀑布、事件流、5 条关联审计、Trace ID | 22-runs-list / 22-run23-* |
| 用量统计 | 20 条模型调用记录与 Token/耗时汇总 | 23-usage |
| 审计与脱敏 | 293 条日志筛选、请求参数与 before/after 中 apiToken=****** | 24-audit-detail |
| 已部署但未前台演示 | 审计日志保留清理（默认 0=关闭）、Trace 采样/Redis pending 周期接管、OTLP 上报、模型路由 Provider/Key/Route CRUD、OAuth 真实令牌换取 | 代码已部署，见 spec/ 与提交记录 |
| 未合入（不在本次演示） | Webhook 事件触发器（PR #83 处于冲突/待处理评审） | 无 |
