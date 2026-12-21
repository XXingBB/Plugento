package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.kernel.api.chat.AccessDeniedException;
import io.github.xiaou61.plugento.kernel.api.mcp.McpArtifactStagingApi;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Map;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.multipart.MultipartFile;

/**
 * MCP 网关产物上传回调接收端点：仅由网关以内部 Bearer Token 调用（AuthFilter 放行并排除 Cookie 会话），
 * 校验 Run 归属后写入 artifacts 暂存区，返回相对引用供 ArtifactCollector 收集登记。
 */
@RestController
@RequestMapping("/api/v1/internal/mcp-gateway")
@ConditionalOnProperty(prefix = "plugento.mcp-gateway", name = "enabled", havingValue = "true")
public class InternalMcpGatewayArtifactController {

    private final McpGatewayProperties properties;
    private final McpArtifactStagingApi stagingApi;

    public InternalMcpGatewayArtifactController(McpGatewayProperties properties,
            McpArtifactStagingApi stagingApi) {
        this.properties = properties;
        this.stagingApi = stagingApi;
    }

    @AuditAction(action = "mcp-gateway.artifact", description = "接收 MCP 网关产物上传", targetType = "artifact")
    @PostMapping(value = "/artifacts", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public Map<String, String> upload(
            @RequestHeader(value = "Authorization", required = false) String authorization,
            @RequestParam("workspaceId") long workspaceId,
            @RequestParam(value = "sessionId", required = false) Long sessionId,
            @RequestParam("runId") long runId,
            @RequestParam(value = "toolCallId", required = false) String toolCallId,
            @RequestParam(value = "serverRef", required = false) String serverRef,
            @RequestParam(value = "tool", required = false) String tool,
            @RequestParam(value = "name", required = false) String name,
            @RequestParam(value = "contentType", required = false) String contentType,
            @RequestParam("file") MultipartFile file) throws IOException {
        String expected = properties.token();
        if (expected.isBlank()) {
            throw new IllegalStateException("MCP 网关 Token 未配置");
        }
        String token = authorization != null && authorization.startsWith("Bearer ")
                ? authorization.substring(7).trim() : "";
        if (!MessageDigest.isEqual(token.getBytes(StandardCharsets.UTF_8),
                expected.getBytes(StandardCharsets.UTF_8))) {
            throw new AccessDeniedException("无效的 MCP 网关 Token");
        }
        McpArtifactStagingApi.StagedArtifact staged = stagingApi.stage(
                workspaceId, sessionId, runId, toolCallId, name, contentType, file.getBytes());
        return Map.of("file", staged.file(), "name", staged.name());
    }
}
