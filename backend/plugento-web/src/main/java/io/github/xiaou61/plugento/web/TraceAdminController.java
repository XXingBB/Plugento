package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.kernel.api.admin.TraceAdminApi;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/admin/trace")
public class TraceAdminController {

    public record TraceSettingsRequest(Boolean samplingEnabled, Double samplingRate) {}

    private final TraceAdminApi traceAdminApi;

    public TraceAdminController(TraceAdminApi traceAdminApi) {
        this.traceAdminApi = traceAdminApi;
    }

    @GetMapping("/settings")
    public TraceAdminApi.TraceSettingsView settings() {
        return traceAdminApi.settings();
    }

    @AuditAction(action = "trace.settings.update", description = "更新运行追踪采样设置", targetType = "trace")
    @PutMapping("/settings")
    public TraceAdminApi.TraceSettingsView update(@RequestBody TraceSettingsRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求体不能为空");
        }
        return traceAdminApi.update(request.samplingEnabled(), request.samplingRate());
    }
}
