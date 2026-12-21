# ADR-0018 · 槽位绑定页按作用域分组并移除拖拽

- 状态：Accepted（修订 ADR-0002 第 6 条中槽位页的 4 组卡片与拖拽交互）
- 日期：2026-12-21
- 相关：[frontend/ux.md](../frontend/ux.md)、[architecture/overview.md](../architecture/overview.md)、[extensions/extensions-and-slots.md](../extensions/extensions-and-slots.md)、[ADR-0002](ADR-0002-multi-agent-and-marketplace.md)

## 背景

管理端「槽位绑定」原按 4 组（执行内核 / 模型与工具 / 存储与身份 / 策略与观测）平铺 14 个槽位并支持拖拽切换。用户反馈页面别扭：槽位混着「平台基础设施」与「Agent 运行能力」两个层级，且 Agent 已有按 Agent 配置的运行底座、模型与技能。排查后确认：14 个槽位中 11 个只有单一实现（HARNESS 的 ACP 实现需配 `PLUGENTO_ACP_COMMAND` 才登记），拖拽大多没有可拖选项；绑定实际是全局内存态，按 workspace 落库但启动不回读，重启恢复默认。

## 决策

1. **按作用域分两组**：Agent 运行能力（HARNESS、CONTEXT、POLICY、TRIGGER）与平台基础设施（MODEL_PROVIDER、TOOL_PROVIDER、MCP_HOST、CHANNEL、EXECUTOR、FILE_STORAGE、IDENTITY、EXTENSION_SOURCE、UI、TELEMETRY），分组说明写明作用范围。
2. **去掉拖拽**：卡片显示说明、当前实现与「可切换 / 仅内置实现」标签；仅 `options > 1` 的槽位渲染「切换为」选项按钮（当前项高亮禁用，点击其他项调用 `PUT /api/v1/slots/{slot}/binding`），单实现槽位只读展示。
3. **页面文案如实说明边界**：顶部提示切换对全平台生效、重启服务后恢复默认实现，Agent 级配置（运行底座、技能与提示词）在「Agent 市场」按 Agent 配置；页头副标题同步更新。

## 后果

- 正面：页面层级与作用范围清楚；不再出现无意义的拖拽；单实现槽位不再伪装成可选项；管理员能看到「重启恢复默认」的真实行为。
- 代价：移除了既有拖拽交互（改为点击切换）；本次只整理页面，不改变 `SlotType`、`SlotRegistry` 与后端接口，Agent 级与平台级的模型分层留待后续。
- 约束：后续若把槽位收窄为平台基础设施或支持 per-Agent 覆盖，需另立 ADR 并同步后端契约。

## 备选方案与否决原因

- 直接把槽位页并入扩展管理：涉及菜单与路由调整，本次先整理页面与交互，暂不合并。
- 保留拖拽仅隐藏单实现槽位：仍保留两层级混排与伪可选交互，不能解决层级困惑，否决。

## 参考

- `frontend/apps/admin/src/App.tsx`（`SLOT_GROUPS`、`tab === 'slots'`）
- `backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/application/SlotAdminService.java`
- `backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/slot/SlotRegistry.java`
