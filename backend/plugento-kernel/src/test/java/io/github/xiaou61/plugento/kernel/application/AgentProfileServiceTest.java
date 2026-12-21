package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.xiaou61.plugento.kernel.persistence.AgentProfileRow;
import java.util.List;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class AgentProfileServiceTest {

    @Test
    @DisplayName("plugin_keys_json 解析：NULL 表示不限制，数组按白名单，非法 JSON 按 fail-closed 空列表")
    void parsePluginKeys() {
        assertThat(AgentProfileService.parsePluginKeys(null)).isNull();
        assertThat(AgentProfileService.parsePluginKeys("  ")).isNull();
        assertThat(AgentProfileService.parsePluginKeys("[]")).isEmpty();
        assertThat(AgentProfileService.parsePluginKeys("[\"excel\",\"text-tools\"]"))
                .containsExactly("excel", "text-tools");
        assertThat(AgentProfileService.parsePluginKeys("{\"bad\":true}")).isEmpty();
        assertThat(AgentProfileService.parsePluginKeys("not-json")).isEmpty();
    }

    @Test
    @DisplayName("pluginAllowed：未设置/无 Agent 不限制；显式列表仅允许所列插件")
    void pluginAllowed() {
        AgentProfileRow legacy = new AgentProfileRow();
        assertThat(AgentProfileService.pluginAllowed(null, "excel")).isTrue();
        assertThat(AgentProfileService.pluginAllowed(legacy, "excel")).isTrue();

        AgentProfileRow unrestricted = new AgentProfileRow();
        unrestricted.pluginKeysJson = null;
        assertThat(AgentProfileService.pluginAllowed(unrestricted, "anything")).isTrue();

        AgentProfileRow restricted = new AgentProfileRow();
        restricted.pluginKeysJson = "[\"excel\"]";
        assertThat(AgentProfileService.pluginAllowed(restricted, "excel")).isTrue();
        assertThat(AgentProfileService.pluginAllowed(restricted, "text-tools")).isFalse();
        assertThat(AgentProfileService.pluginAllowed(restricted, null)).isFalse();

        AgentProfileRow none = new AgentProfileRow();
        none.pluginKeysJson = "[]";
        assertThat(AgentProfileService.pluginAllowed(none, "excel")).isFalse();
    }
}
