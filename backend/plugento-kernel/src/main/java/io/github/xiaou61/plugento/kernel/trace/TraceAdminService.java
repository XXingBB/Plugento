package io.github.xiaou61.plugento.kernel.trace;

import io.github.xiaou61.plugento.common.util.AuditChanges;
import io.github.xiaou61.plugento.common.util.Json;
import io.github.xiaou61.plugento.kernel.api.admin.TraceAdminApi;
import io.github.xiaou61.plugento.kernel.persistence.WorkspaceSettingMapper;
import jakarta.annotation.PostConstruct;
import jakarta.annotation.PreDestroy;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.databind.JsonNode;

/** 管理端运行追踪设置：在 TraceProperties 上动态生效，并持久化到 workspace_settings（全局 system 行）。 */
@Service
public class TraceAdminService implements TraceAdminApi {

    private static final Logger log = LoggerFactory.getLogger(TraceAdminService.class);
    private static final long GLOBAL_WORKSPACE_ID = 0L;
    private static final String SETTING_KEY = "trace.sampling";
    private static final long REFRESH_INTERVAL_MS = 2_000L;

    private final TraceProperties properties;
    private final TraceRecorderImpl recorder;
    private final TraceWorker worker;
    private final WorkspaceSettingMapper settingMapper;
    private final ScheduledExecutorService refresher = Executors.newSingleThreadScheduledExecutor(runnable -> {
        Thread thread = new Thread(runnable, "plugento-trace-settings-refresh");
        thread.setDaemon(true);
        return thread;
    });
    private volatile String lastAppliedJson;

    public TraceAdminService(TraceProperties properties, TraceRecorderImpl recorder,
            TraceWorker worker, WorkspaceSettingMapper settingMapper) {
        this.properties = properties;
        this.recorder = recorder;
        this.worker = worker;
        this.settingMapper = settingMapper;
    }

    @PostConstruct
    void start() {
        refreshFromStore();
        refresher.scheduleWithFixedDelay(
                this::refreshFromStore, REFRESH_INTERVAL_MS, REFRESH_INTERVAL_MS, TimeUnit.MILLISECONDS);
    }

    @PreDestroy
    void stop() {
        refresher.shutdownNow();
    }

    /**
     * 轮询共享 workspace_settings 行并应用到本进程，使多副本在任一节点 PUT 后最多 2s 内收敛。
     */
    void refreshFromStore() {
        List<String> values = settingMapper.findValue(GLOBAL_WORKSPACE_ID, SETTING_KEY);
        if (values == null || values.isEmpty() || values.get(0) == null || values.get(0).isBlank()) {
            return;
        }
        String raw = values.get(0);
        if (Objects.equals(raw, lastAppliedJson)) {
            return;
        }
        try {
            JsonNode node = Json.mapper().readTree(raw);
            TraceProperties.SamplingPolicy current = properties.samplingPolicy();
            boolean enabled = node.path("samplingEnabled").isBoolean()
                    ? node.path("samplingEnabled").asBoolean() : current.enabled();
            double rate = node.path("samplingRate").isNumber()
                    ? node.path("samplingRate").asDouble() : current.rate();
            properties.applySamplingPolicy(enabled, rate);
            lastAppliedJson = raw;
        } catch (Exception e) {
            log.warn("读取追踪采样设置失败，使用环境变量默认值：{}", e.getMessage());
        }
    }

    @Override
    public TraceSettingsView settings() {
        TraceProperties.SamplingPolicy policy = properties.samplingPolicy();
        return new TraceSettingsView(
                properties.isEnabled(),
                policy.enabled(),
                policy.rate(),
                recorder.enqueuedCount(),
                recorder.droppedCount(),
                recorder.sampledOutCount(),
                worker.writtenMessages(),
                worker.failedBatches(),
                worker.lastBatchLatencyMs(),
                worker.averageBatchLatencyMs());
    }

    @Override
    @Transactional
    public TraceSettingsView update(Boolean samplingEnabled, Double samplingRate) {
        if (samplingEnabled == null && samplingRate == null) {
            throw new IllegalArgumentException("samplingEnabled 与 samplingRate 至少提供一个");
        }
        if (samplingRate != null && (samplingRate < 0.0 || samplingRate > 1.0)) {
            throw new IllegalArgumentException("samplingRate 必须在 0~1 之间");
        }
        TraceProperties.SamplingPolicy beforePolicy = properties.samplingPolicy();
        boolean nextEnabled = samplingEnabled == null ? beforePolicy.enabled() : samplingEnabled;
        double nextRate = samplingRate == null ? beforePolicy.rate() : samplingRate;
        properties.applySamplingPolicy(nextEnabled, nextRate);
        Map<String, Object> before = new LinkedHashMap<>();
        before.put("samplingEnabled", beforePolicy.enabled());
        before.put("samplingRate", beforePolicy.rate());
        Map<String, Object> after = new LinkedHashMap<>();
        after.put("samplingEnabled", nextEnabled);
        after.put("samplingRate", nextRate);
        AuditChanges.record("traceSettings", before, after);
        Map<String, Object> stored = new LinkedHashMap<>();
        stored.put("samplingEnabled", nextEnabled);
        stored.put("samplingRate", nextRate);
        String json = Json.stringify(stored);
        settingMapper.upsert(GLOBAL_WORKSPACE_ID, SETTING_KEY, json, Instant.now());
        lastAppliedJson = json;
        return settings();
    }
}
