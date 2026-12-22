# 实测记录与验证证据 · 2026-12-22

## 1. 演示环境部署

- 代码基线：本地未推送提交 `22a945d2`（MCP 网关 per-tool 管理调用 + mock MCP）与 `a53eea41`（站点 favicon），合并 `origin/master` 上已合入的 #79 / #81 / #82 / #84 / #87，形成本地集成分支 `demo/rc1`（未推送）。
- 构建：`mvn -B -DskipTests package` 成功（jar 约 62MB）；`pnpm -r build` 成功（web / admin / gateway）。
- 部署：替换演示环境 `app.jar` 与 `/var/www/plugento/{admin,web}`，重启 `plugento.service`；旧 jar 与前端目录已按时间戳备份。
- 数据库：Flyway 应用迁移 `V20261221150000__scheduled_tasks.sql`，schema 版本到 `20261221150000`。
- 服务状态：`/actuator/health` 200 UP；管理端新 bundle 含「定时任务」菜单。
- 环境补齐：演示服务器原未部署 `sdk/plugin-sdk-python`，导致目录插件 text-tools 启动失败（`Client failed to initialize`）；已把 SDK 文件补到 `/opt/plugento-app/sdk/plugin-sdk-python/`，之后 text-tools 正常加载（社区信任等级确认卡实测通过）。
- 模型路由：在管理端新建默认模型配置，Base URL 指向本机模型路由网关，模型 `deepseek-v4.1-flash`，上下文窗口 128000，API Key 为网关已签发的客户端 Key（只写不回显）。

## 2. 业务流程实测结果

| 项 | 结果 |
| --- | --- |
| 成员 | 新增 `finance01`（财务专员-小李，MEMBER），登录工作台成功，会话 Cookie 与管理端共用 |
| 技能 | 新建 `supplier-reconcile-monthly`「供应商月度对账」 |
| 对账主 Run | Run#23（会话 24）`COMPLETED`，9 个步骤：1 LLM_CALL + 8 TOOL_CALL（excel__list_sheets ×2、excel__read_table ×2、excel__diff_tables、excel__write_result、report-tools__format_summary、mock-erp__make_artifact），两次确认卡（run.confirm ×2） |
| 产物校验 | 下载 `供应商对账差异表_2026-12.xlsx`：`A004 右表缺失`、`A006 左表缺失`、`A002 应付金额 850→900`，共 3 条；`供应商对账报告_2026-12.txt` 含汇总、明细与处理建议 |
| 报告插件工具 | report-tools__format_summary 正常返回 `{"total":3,"missing":2,"changed":1}` |
| 社区插件 | 修复 SDK 路径后，text-tools__word_count 触发确认卡，确认后返回字符数 9 / 词数 1 / 行数 1 |
| MCP 网关 | `add` 试调用返回 `12+30=42`；工作区 1 凭据覆盖后 `whoami` 返回 `Authorization: Bearer demo-erp-token`、`X-Erp-Workspace: ws-1-finance`；`mock-erp__make_artifact` 经网关回调登记为工作台产物 |
| 插件生命周期 | 上传 report-tools 0.1.0 → 配置 prefix「【月末对账】」+ secret（回显「已配置，留空保持不变」）→ 上传 0.2.0 → 回滚 0.1.0 → 日志抽屉「会话已连接/READY」→ 停用/启用 text-tools → 卸载 report-tools；从 MCP 网关接入 mock-erp（8 工具，verified） |
| 外部底座 | 「外部底座助手」（claude-code，Docker）运行成功，回复确认存在 `/.dockerenv`，容器主机名 `0d0545efbb51`，1+1=2 |
| 定时任务 | 任务 #1「每 30 秒对账待办播报」`*/30 * * * * *` 绑定会话 26；09:24:36 自动启动 Run#27，09:24:42 `COMPLETED`（promptTokens 3572 / completionTokens 724）；09:25:02 停用 |
| 运行追踪 | Run#23 详情 Trace ID `…0017`，步骤瀑布 9 步；事件 6 条；关联审计 5 条 |
| 用量统计 | 页面列出 20 条记录（第一页 10 条），含 Run#23 的 Token 与耗时 |
| 操作日志 | 293 条；筛选 `extension.config.update` 后详情中请求参数与 before/after 的 `apiToken` 均为 `******` |
| 路由网关 | 演示后总请求 17（15 成功 / 2 失败，失败为之前测试留存），Prompt Tokens 28.1K、缓存命中 16.8K；请求详情显示上下文窗口已用 1.4%（1.8K/128K）与分块 |

## 3. 未纳入本次前台演示

- Webhook 事件触发器（PR #83 尚未合并，当前与 master 冲突且评审意见未处理完）。
- OAuth/OBO 真实令牌换取：只展示了配置弹窗，演示环境未接真实 IdP / token 端点。
- OTLP 外部上报、审计日志保留清理（默认 0=关闭）、Trace Redis pending 周期接管、模型路由 Provider/Key/Route CRUD 等后台能力：代码已部署，本剧本未用前台界面逐一操作。

## 4. 脱敏说明

- 交付目录中不含任何真实账号口令、API Key、服务器地址或连接串。
- 截图中原有的访问 IP 已在 `24-audit-detail.png` 打码为 `***.***.***.***`；含真实上游 Base URL 的「运行底座编辑弹窗」截图未收录。
