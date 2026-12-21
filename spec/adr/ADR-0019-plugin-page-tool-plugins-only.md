# ADR-0019 · 插件管理页只展示工具插件并卡片化

- 状态：Accepted
- 日期：2026-12-21
- 相关：[frontend/ux.md](../frontend/ux.md)、[extensions/extensions-and-slots.md](../extensions/extensions-and-slots.md)、[architecture/overview.md](../architecture/overview.md)

## 背景

原「扩展管理」页用一张表格（ID / 类型 / 可信等级 / 操作）列出 `/api/v1/extensions` 的全部扩展，把 16 个 `builtin-*` 平台槽位实现（harness、llm、mcp、executor、policy、identity 等）和 `excel`、`text-tools` 这类真正的工具插件混在一起；标题下文案「支持 zip 安装、配置密钥、日志查看与版本回滚」只描述运维动作，没有说明插件能给 Agent 增加什么能力；唯一安装入口是上传 zip，用户看不到"可装什么"。用户反馈页面抽象、不知道为什么要装插件。

## 决策

1. **页面更名「插件管理」**，副标题改为结果导向：「给 Agent 增加能力的工具包，启用后可在『Agent 市场』的技能组合中使用」。
2. **只展示工具插件**：过滤 `kind=TOOL_PLUGIN` 且 `builtin=false` 的扩展；`builtin-*` 属于平台槽位实现，只在「槽位绑定」页出现。当前前端拉取 `GET /api/v1/extensions?page=1&size=100` 后过滤，不改后端接口。
3. **卡片网格**（沿用 `plugento-market-card`）：图标占位 + 名称、版本、启停 Badge、简介、可信等级中文标签（官方内置 / 已验证 / 社区，悬停说明确认规则）；底部操作「配置 / 日志 / 版本」与「启用 / 停用」。
4. **zip 上传降为次级入口**：右上角默认按钮「上传插件包 zip」（≤20MB），说明用于安装自己开发或拿到的插件包；无插件时显示空态引导。
5. 配置/日志/版本仍复用现有 Modal/Drawer，仅把「扩展配置/扩展已停用」等文案统一为「插件」。

## 后果

- 正面：页面只回答「给 Agent 装了什么能力」，平台内部实现不再干扰；card 上的能力描述与信任标签让非开发者也能判断是否启用。
- 代价：前端固定拉取最多 100 条扩展后过滤，工具插件超过 100 个时需要后端增加 kind/builtin 过滤参数；仍没有插件目录/市场与卸载接口，本次只整理已安装插件的展示与入口，不伪造可安装清单。
- 约束：后续若接入插件仓库，可在卡片网格上方增加「可安装插件」区，复用同一卡片结构。

## 备选方案与否决原因

- 后端先加过滤参数再改页面：改动面更大，本次先纯前端整理，后端过滤作为工具插件增多后的优化项。
- 保留表格仅隐藏 builtin 行：仍缺能力描述与结果导向的文案，用户依然不知道装插件能干什么，否决。

## 参考

- `frontend/apps/admin/src/App.tsx`（`tab === 'extensions'`、`TRUST_LEVEL_META`）
- `backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/application/ExtensionAdminService.java`
