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

        new StdioMcpHost().applySafeEnvironment(builder, Map.of("PLUGENTO_CONFIG_x", "1"));

        assertThat(builder.environment())
                .containsEntry("PATH", "C:\\safe")
                .containsEntry("PLUGENTO_CONFIG_x", "1")
                .doesNotContainKeys("JAVA_HOME", "OPENAI_API_KEY");
    }

    @Test
    @DisplayName("PLUGENTO_PLUGIN_ENV_PASSTHROUGH 的逗号项会 trim 去重并生效")
    void normalizesPassthroughEntries() {
        ProcessBuilder builder = new ProcessBuilder("python", "-c", "pass");
        builder.environment().put("FOO", "1");
        builder.environment().put("BAR", "2");
        builder.environment().put("BAZ", "3");

        new StdioMcpHost(" FOO, BAR,FOO ").applySafeEnvironment(builder, Map.of());

        assertThat(builder.environment()).containsEntry("FOO", "1").containsEntry("BAR", "2")
                .doesNotContainKey("BAZ");
    }
}
