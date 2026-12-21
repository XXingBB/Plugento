package io.github.xiaou61.plugento.kernel.api.admin;

import java.util.List;

/** 管理端上传 zip 安装扩展、从 MCP 网关生成接入包、查看版本历史、回滚与卸载。实现位于装配层（需要 McpHost/ToolRegistry）。 */
public interface ExtensionInstallApi {

    record GatewayPluginInstallRequest(String id, String name, String description, String serverRef,
            List<String> tools, String trustLevel) {
        public GatewayPluginInstallRequest {
            tools = tools == null ? List.of() : List.copyOf(tools);
        }
    }

    ExtensionView installZip(long workspaceId, String fileName, byte[] zipBytes);

    List<ExtensionVersionView> listVersions(long workspaceId, String extensionId);

    ExtensionView rollback(long workspaceId, String extensionId, String version);

    void uninstall(long workspaceId, String extensionId);

    ExtensionView installGatewayPlugin(long workspaceId, GatewayPluginInstallRequest request);
}
