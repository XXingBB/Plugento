package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.mcp.McpArtifactStagingApi;
import io.github.xiaou61.plugento.kernel.persistence.RunMapper;
import io.github.xiaou61.plugento.kernel.persistence.RunRow;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Optional;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class McpArtifactStagingServiceTest {

    @TempDir
    Path tempDir;

    @Test
    @DisplayName("产物暂存：校验 Run 归属、清洗文件名并写入 gateway-<runId> 目录")
    void stagesArtifactUnderRunDirectory() throws Exception {
        McpArtifactStagingService service = new McpArtifactStagingService(runMapper(true, 20L), tempDir.toString(), 1);
        byte[] content = "hello-artifact".getBytes(StandardCharsets.UTF_8);
        McpArtifactStagingApi.StagedArtifact staged = service.stage(
                1L, 20L, 9L, "call-1", "../evil/报告.txt", "text/plain", content);
        assertThat(staged.name()).isEqualTo("报告.txt");
        assertThat(staged.file()).startsWith("gateway-9/").endsWith("__报告.txt").doesNotContain("..");
        Path stored = tempDir.resolve(staged.file());
        assertThat(Files.isRegularFile(stored)).isTrue();
        assertThat(Files.readAllBytes(stored)).isEqualTo(content);

        assertThatThrownBy(() -> service.stage(1L, 21L, 9L, "call-1", "a.txt", null, content))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("sessionId");
        assertThatThrownBy(() -> service.stage(2L, 20L, 9L, "call-1", "a.txt", null, content))
                .isInstanceOf(NotFoundException.class);
        assertThatThrownBy(() -> service.stage(1L, 20L, 9L, "call-1", "big.bin", null, new byte[1024 * 1024 + 1]))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("大小上限");
    }

    private static RunMapper runMapper(boolean found, long sessionId) {
        return (RunMapper) Proxy.newProxyInstance(
                RunMapper.class.getClassLoader(),
                new Class<?>[] {RunMapper.class},
                (proxy, method, args) -> {
                    if ("findByIdAndWorkspace".equals(method.getName())) {
                        long workspaceId = (Long) args[1];
                        if (!found || workspaceId != 1L) {
                            return Optional.empty();
                        }
                        RunRow row = new RunRow();
                        row.id = (Long) args[0];
                        row.sessionId = sessionId;
                        row.status = "RUNNING";
                        return Optional.of(row);
                    }
                    return null;
                });
    }
}
