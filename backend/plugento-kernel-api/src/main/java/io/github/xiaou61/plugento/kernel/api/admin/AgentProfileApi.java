package io.github.xiaou61.plugento.kernel.api.admin;

import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import java.util.List;

public interface AgentProfileApi {

    record AgentProfileView(long id, String name, String description, String systemPrompt,
            Long modelProfileId, boolean isDefault, boolean enabled, String icon, String category,
            List<String> skillKeys, String runtimeKind, List<String> pluginKeys) {
        public AgentProfileView {
            skillKeys = skillKeys == null ? List.of() : List.copyOf(skillKeys);
            runtimeKind = runtimeKind == null || runtimeKind.isBlank() ? "NATIVE" : runtimeKind;
            // pluginKeys 保持可空：null 表示兼容旧行为（全部已启用插件），[] 表示不授予任何插件工具
            pluginKeys = pluginKeys == null ? null : List.copyOf(pluginKeys);
        }
    }

    record AgentProfileInput(String name, String description, String systemPrompt,
            Long modelProfileId, Boolean isDefault, Boolean enabled, String icon, String category,
            List<String> skillKeys, String runtimeKind, List<String> pluginKeys) {}

    record AgentTemplate(String key, String name, String icon, String category, String description,
            String systemPrompt, List<String> skillKeys) {
        public AgentTemplate {
            skillKeys = skillKeys == null ? List.of() : List.copyOf(skillKeys);
        }
    }

    PageResult<AgentProfileView> list(long workspaceId, PageQuery query);

    List<AgentProfileView> listEnabled(long workspaceId);

    List<AgentTemplate> templates();

    AgentProfileView installTemplate(long workspaceId, String templateKey);

    AgentProfileView create(long workspaceId, AgentProfileInput input);

    AgentProfileView update(long workspaceId, long id, AgentProfileInput input);

    void delete(long workspaceId, long id);
}
