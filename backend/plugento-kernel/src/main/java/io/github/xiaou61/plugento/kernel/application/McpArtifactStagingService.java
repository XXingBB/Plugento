package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.mcp.McpArtifactStagingApi;
import io.github.xiaou61.plugento.kernel.persistence.RunMapper;
import io.github.xiaou61.plugento.kernel.persistence.RunRow;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.UUID;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

/** 接收 MCP 网关上传回调的产物暂存落盘：写入 artifacts/gateway-&lt;runId&gt;/，由 ArtifactCollector 登记后清理。 */
@Service
public class McpArtifactStagingService implements McpArtifactStagingApi {

    private final RunMapper runMapper;
    private final Path artifactsRoot;
    private final int maxArtifactMb;

    public McpArtifactStagingService(RunMapper runMapper,
            @Value("${plugento.files.artifacts-dir:data/artifacts}") String artifactsDir,
            @Value("${plugento.mcp-gateway.max-artifact-mb:20}") int maxArtifactMb) {
        this.runMapper = runMapper;
        this.artifactsRoot = Path.of(artifactsDir).toAbsolutePath().normalize();
        this.maxArtifactMb = maxArtifactMb <= 0 ? 20 : maxArtifactMb;
    }

    @Override
    public StagedArtifact stage(long workspaceId, Long sessionId, long runId, String toolCallId,
            String name, String contentType, byte[] content) {
        if (content == null) {
            throw new IllegalArgumentException("产物内容为空");
        }
        long maxBytes = (long) maxArtifactMb * 1024 * 1024;
        if (content.length > maxBytes) {
            throw new IllegalArgumentException("产物超过大小上限 " + maxArtifactMb + " MB");
        }
        RunRow run = runMapper.findByIdAndWorkspace(runId, workspaceId)
                .orElseThrow(() -> new NotFoundException("Run 不存在或不属于该工作区：" + runId));
        if (sessionId != null && !sessionId.equals(run.sessionId)) {
            throw new IllegalArgumentException("sessionId 与 Run 不一致");
        }
        String safeName = sanitizeName(name);
        String dirName = "gateway-" + runId;
        Path dir = artifactsRoot.resolve(dirName).normalize();
        if (!dir.startsWith(artifactsRoot)) {
            throw new IllegalArgumentException("产物目录非法");
        }
        try {
            Files.createDirectories(dir);
            String uniqueName = UUID.randomUUID().toString().replace("-", "") + "__" + safeName;
            Path target = dir.resolve(uniqueName).normalize();
            if (!target.startsWith(dir)) {
                throw new IllegalArgumentException("产物文件名非法");
            }
            Files.write(target, content);
            String relative = artifactsRoot.relativize(target).toString().replace('\\', '/');
            return new StagedArtifact(relative, safeName);
        } catch (IOException e) {
            throw new IllegalStateException("写入产物暂存区失败：" + e.getMessage(), e);
        }
    }

    private static String sanitizeName(String raw) {
        String name = raw == null ? "" : raw.trim();
        int slash = Math.max(name.lastIndexOf('/'), name.lastIndexOf('\\'));
        if (slash >= 0) {
            name = name.substring(slash + 1);
        }
        name = name.replaceAll("[\\p{Cntrl}]", "").trim();
        if (name.isEmpty() || ".".equals(name) || "..".equals(name)) {
            name = "artifact.bin";
        }
        return name.length() > 120 ? name.substring(name.length() - 120) : name;
    }
}
