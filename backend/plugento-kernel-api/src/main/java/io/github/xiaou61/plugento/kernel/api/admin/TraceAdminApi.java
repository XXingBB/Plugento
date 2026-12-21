package io.github.xiaou61.plugento.kernel.api.admin;

/** 管理端运行追踪设置：采样开关/采样率（持久化到 workspace_settings）与进程内指标。 */
public interface TraceAdminApi {

    record TraceSettingsView(
            boolean traceEnabled,
            boolean samplingEnabled,
            double samplingRate,
            long enqueuedCount,
            long droppedCount,
            long sampledOutCount,
            long writtenMessages,
            long failedBatches,
            long lastBatchLatencyMs,
            long averageBatchLatencyMs) {}

    TraceSettingsView settings();

    TraceSettingsView update(Boolean samplingEnabled, Double samplingRate);
}
