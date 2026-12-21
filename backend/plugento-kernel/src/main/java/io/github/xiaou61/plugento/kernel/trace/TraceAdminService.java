package io.github.xiaou61.plugento.kernel.trace;

import io.github.xiaou61.plugento.common.util.AuditChanges;
import io.github.xiaou61.plugento.common.util.Json;
import io.github.xiaou61.plugento.kernel.api.admin.TraceAdminApi;
import io.github.xiaou61.plugento.kernel.persistence.WorkspaceSettingMapper;
import jakarta.annotation.PostConstruct;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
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

    private final TraceProperties properties;
    private final TraceRecorderImpl recorder;
    private final TraceWorker worker;
    private final WorkspaceSettingMapper settingMapper;

    public TraceAdminService(TraceProperties properties, TraceRecorderImpl recorder,
            TraceWorker worker, WorkspaceSettingMapper settingMapper) {
        this.properties = properties;
        this.recorder = recorder;
        this.worker = worker;
        this.settingMapper = settingMapper;
    }

    @PostConstruct
    void loadPersisted() {
        List<String> values = settingMapper.findValue(GLOBAL_WORKSPACE_ID, SETTING_KEY);
        if (values == null || values.isEmpty() || values.get(0) == null || values.get(0).isBlank()) {
            return;
        }
        try {
            JsonNode node = Json.mapper().readTree(values.get(0));
            if (node.path("samplingEnabled").isBoolean()) {
                properties.setSamplingEnabled(node.path("samplingEnabled").asBoolean());
            }
            if (node.path("samplingRate").isNumber()) {
                properties.setSamplingRate(node.path("samplingRate").asDouble());
            }
        } catch (Exception e) {
            log.warn("读取追踪采样设置失败，使用环境变量默认值：{}", e.getMessage());
        }
    }

    @Override
    public TraceSettingsView settings() {
        return new TraceSettingsView(
                properties.isEnabled(),
                properties.isSamplingEnabled(),
                properties.getSamplingRate(),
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
        boolean beforeEnabled = properties.isSamplingEnabled();
        double beforeRate = properties.getSamplingRate();
        if (samplingEnabled != null) {
            properties.setSamplingEnabled(samplingEnabled);
        }
        if (samplingRate != null) {
            properties.setSamplingRate(samplingRate);
        }
        Map<String, Object> before = new LinkedHashMap<>();
        before.put("samplingEnabled", beforeEnabled);
        before.put("samplingRate", beforeRate);
        Map<String, Object> after = new LinkedHashMap<>();
        after.put("samplingEnabled", properties.isSamplingEnabled());
        after.put("samplingRate", properties.getSamplingRate());
        AuditChanges.record("traceSettings", before, after);
        Map<String, Object> stored = new LinkedHashMap<>();
        stored.put("samplingEnabled", properties.isSamplingEnabled());
        stored.put("samplingRate", properties.getSamplingRate());
        settingMapper.upsert(GLOBAL_WORKSPACE_ID, SETTING_KEY, Json.stringify(stored), Instant.now());
        return settings();
    }
}
