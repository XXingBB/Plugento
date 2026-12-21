# ADR-0022 · 运行追踪采样率的管理端全局覆盖

- 状态：Accepted
- 日期：2026-12-21
- 相关：[operations/audit-and-tracing.md](../operations/audit-and-tracing.md)、[api/api.md](../api/api.md)、[architecture/data-model.md](../architecture/data-model.md)、[ADR-0006](ADR-0006-otlp-protobuf-grpc-sampling-trace-ui.md)

## 背景

ADR-0006 的 Head 采样只由 `PLUGENTO_TRACE_SAMPLING_ENABLED` / `PLUGENTO_TRACE_SAMPLING_RATE` 配置，修改要重启进程。压测后需要按结果调优，但管理端没有可视化入口，也看不到丢弃/延迟指标。

## 决策

1. **全局持久化覆盖**：`workspace_settings` 的全局 system 行（`workspace_id=0`, `setting_key=trace.sampling`）保存 `{samplingEnabled, samplingRate}`；有该行时优先于环境变量默认值，无该行时回退 `PLUGENTO_TRACE_SAMPLING_*`。管理端 `GET/PUT /api/v1/admin/trace/settings`，仅 ADMIN 可调用，写操作审计 `trace.settings.update`。
2. **运行时生效**：`TraceProperties` 维护不可变 `SamplingPolicy(enabled, rate)` 快照（`samplingPolicy()` 原子读取，`applySamplingPolicy(enabled, rate)` 一次写入）；`TraceRecorderImpl` 每次采样判定只读一次快照，避免读到半更新状态。
3. **多副本收敛**：副本每 2s 轮询共享 `workspace_settings` 行并应用到本地 `TraceProperties`（`TraceAdminService.refreshFromStore()`）；写入副本立即生效，其他副本最多 2s 收敛。无 Redis 依赖，也适用于同库多实例。
4. **指标**：同一 GET 返回进程内计数 `enqueuedCount/droppedCount/sampledOutCount/writtenMessages/failedBatches/lastBatchLatencyMs/averageBatchLatencyMs`（不跨副本聚合）。
5. 采样作用于所有 workspace，不做 per-workspace 采样（同一 trace 必须使用同一判定）。

## 后果

- 正面：压测后可在管理端直接调采样率，无需重启；多副本使用同一持久化配置并最终一致；采样判定的读写有明确的内存可见性保证。
- 代价：其他副本存在 ≤2s 的收敛窗口；指标是单副本进程内计数；`workspace_settings` 全局行成为额外持久化状态，删除后回退环境变量。
- 约束：`samplingRate` 取值 0~1（400 校验）；全局设置对所有 workspace 生效。

## 备选方案与否决原因

- 仅支持环境变量：必须重启，管理端无可视化入口，否决。
- 每 workspace 独立采样：同一 trace 跨 workspace 时判定可能不一致，且增加配置复杂度，否决。
- 引入 Redis Pub/Sub 即时广播：多一套依赖与故障面；轮询共享表即可满足 2s 收敛，否决（后续如需要可替换）。

## 参考

- `backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/trace/TraceAdminService.java`
- `backend/plugento-kernel/src/main/java/io/github/xiaou61/plugento/kernel/trace/TraceProperties.java`
- `backend/plugento-app/src/test/java/io/github/xiaou61/plugento/TraceAdminSettingsIntegrationTest.java`
