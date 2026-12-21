-- Agent 级工具范围：NULL = 兼容旧行为（可见工作区全部已启用插件工具）；JSON 数组 = 仅可见所列插件
ALTER TABLE agent_profiles ADD COLUMN plugin_keys_json JSON NULL AFTER skill_keys_json;
