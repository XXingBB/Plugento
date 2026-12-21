package io.github.xiaou61.plugento.kernel.extension;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class ExtensionManagerMcpTest {

    @TempDir
    Path tempDir;

    @Test
    @DisplayName("网关插件清单：解析 mcp.serverRef / 白名单 / 超时与 skills[].tools")
    void parsesGatewayManifest() throws IOException {
        Path dir = writePlugin("""
                {
                  "apiVersion": "plugento/v1",
                  "id": "gateway-demo",
                  "name": "网关示例",
                  "version": "0.1.0",
                  "kind": "tool-plugin",
                  "trustLevel": "verified",
                  "mcp": {
                    "transport": "gateway",
                    "serverRef": "excel-mcp",
                    "tools": ["list_sheets", "diff_tables"],
                    "timeoutSeconds": 30
                  },
                  "skills": [
                    { "key": "demo-skill", "name": "示例技能", "file": "skills/demo.md", "tools": ["diff_tables"] }
                  ]
                }
                """, "skills/demo.md");
        ExtensionManager.LoadedPlugin plugin = manager().loadPluginDirectory(dir);
        assertThat(plugin.runtime()).isNull();
        assertThat(plugin.mcp()).isNotNull();
        assertThat(plugin.mcp().serverRef()).isEqualTo("excel-mcp");
        assertThat(plugin.mcp().tools()).containsExactly("list_sheets", "diff_tables");
        assertThat(plugin.mcp().timeoutSeconds()).isEqualTo(30);
        assertThat(plugin.skills()).hasSize(1);
        assertThat(plugin.skills().get(0).tools()).containsExactly("diff_tables");
    }

    @Test
    @DisplayName("网关插件清单：tools 缺省或 * 表示不限制，超时默认 60")
    void defaultsWildcardTools() throws IOException {
        Path dir = writePlugin("""
                {
                  "apiVersion": "plugento/v1",
                  "id": "gateway-all",
                  "name": "全部工具",
                  "version": "0.1.0",
                  "kind": "tool-plugin",
                  "mcp": { "transport": "gateway", "serverRef": "srv-a", "tools": "*" }
                }
                """);
        ExtensionManager.LoadedPlugin plugin = manager().loadPluginDirectory(dir);
        assertThat(plugin.mcp().tools()).isEmpty();
        assertThat(plugin.mcp().timeoutSeconds()).isEqualTo(60);
    }

    @Test
    @DisplayName("网关插件清单：非法组合与字段被拒绝")
    void rejectsInvalidGatewayManifests() throws IOException {
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"both","name":"x","version":"0.1.0","kind":"tool-plugin",
                 "runtime":{"type":"stdio","command":["python","server.py"]},
                 "mcp":{"transport":"gateway","serverRef":"srv"}}
                """, "不能同时声明 mcp 与 runtime");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"badref","name":"x","version":"0.1.0","kind":"tool-plugin",
                 "mcp":{"transport":"gateway","serverRef":"Bad_Ref"}}
                """, "serverRef");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"badtransport","name":"x","version":"0.1.0","kind":"tool-plugin",
                 "mcp":{"transport":"http","serverRef":"srv"}}
                """, "mcp.transport");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"secretexample","name":"x","version":"0.1.0","kind":"tool-plugin",
                 "mcp":{"transport":"gateway","serverRef":"srv"},
                 "config":[{"key":"apiToken","label":"Token","type":"secret"}]}
                """, "不支持 secret");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"none","name":"x","version":"0.1.0","kind":"tool-plugin"}
                """, "必须声明 runtime（stdio）或 mcp");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"dupe","name":"x","version":"0.1.0","kind":"tool-plugin",
                 "mcp":{"transport":"gateway","serverRef":"srv","tools":["a","a"]}}
                """, "重复工具名");
        assertRejected("""
                {"apiVersion":"plugento/v1","id":"badkind","name":"x","version":"0.1.0","kind":"ui",
                 "mcp":{"transport":"gateway","serverRef":"srv"}}
                """, "仅支持 kind=tool-plugin");
    }

    @Test
    @DisplayName("unregisterPlugin：卸载安装副本后恢复 extensionsDir 下同 id 的目录插件")
    void unregisterRestoresDirectoryCopy() throws IOException {
        String manifest = """
                {"apiVersion":"plugento/v1","id":"same-id","name":"同名插件","version":"0.1.0","kind":"tool-plugin",
                 "mcp":{"transport":"gateway","serverRef":"srv"}}
                """;
        Path source = tempDir.resolve("same-id");
        Files.createDirectories(source);
        Files.writeString(source.resolve("plugin.json"), manifest, StandardCharsets.UTF_8);
        ExtensionManager manager = manager();
        manager.loadPluginDirectory(source);
        Path installed = tempDir.resolve("installed").resolve("same-id");
        Files.createDirectories(installed);
        Files.writeString(installed.resolve("plugin.json"), manifest, StandardCharsets.UTF_8);
        manager.loadPluginDirectory(installed);
        assertThat(manager.isInstalled("same-id")).isTrue();

        ExtensionManager.LoadedPlugin restored = manager.unregisterPlugin("same-id");

        assertThat(restored).isNotNull();
        assertThat(restored.directory()).isEqualTo(source.toAbsolutePath().normalize());
        assertThat(manager.isInstalled("same-id")).isFalse();
        assertThat(manager.loadedPlugin("same-id")).isPresent();
    }

    private void assertRejected(String manifest, String messagePart) throws IOException {
        Path dir = writePlugin(manifest);
        assertThatThrownBy(() -> manager().loadPluginDirectory(dir))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining(messagePart);
    }

    private Path writePlugin(String manifest, String... files) throws IOException {
        Path dir = Files.createTempDirectory(tempDir, "plugin-");
        Files.writeString(dir.resolve("plugin.json"), manifest, StandardCharsets.UTF_8);
        for (String file : files) {
            Path path = dir.resolve(file);
            Files.createDirectories(path.getParent());
            Files.writeString(path, "skill prompt", StandardCharsets.UTF_8);
        }
        return dir;
    }

    private ExtensionManager manager() {
        return new ExtensionManager(tempDir.toString(), tempDir.resolve("installed").toString());
    }
}
