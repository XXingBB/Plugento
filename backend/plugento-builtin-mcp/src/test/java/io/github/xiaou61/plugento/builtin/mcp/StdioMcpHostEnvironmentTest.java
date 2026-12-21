package io.github.xiaou61.plugento.builtin.mcp;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class StdioMcpHostEnvironmentTest {

    @Test
    @DisplayName("插件子进程只继承白名单环境变量，宿主密钥不泄漏")
    void filtersHostEnvironment() {
        ProcessBuilder builder = new ProcessBuilder("python", "-c", "pass");
        builder.environment().put("PATH", "C:\\safe");
        builder.environment().put("JAVA_HOME", "C:\\java");
        builder.environment().put("OPENAI_API_KEY", "secret");

        StdioMcpHost.applySafeEnvironment(builder, Map.of("PLUGENTO_CONFIG_x", "1"));

        assertThat(builder.environment())
                .containsEntry("PATH", "C:\\safe")
                .containsEntry("PLUGENTO_CONFIG_x", "1")
                .doesNotContainKeys("JAVA_HOME", "OPENAI_API_KEY");
    }
}
