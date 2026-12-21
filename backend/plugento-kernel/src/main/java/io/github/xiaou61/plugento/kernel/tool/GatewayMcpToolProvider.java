package io.github.xiaou61.plugento.kernel.tool;

import io.github.xiaou61.plugento.kernel.api.core.ToolDescriptor;
import io.github.xiaou61.plugento.kernel.api.core.ToolResult;
import io.github.xiaou61.plugento.kernel.api.mcp.McpCallResult;
import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayCallRequest;
import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayClient;
import io.github.xiaou61.plugento.kernel.api.mcp.McpToolDefinition;
import io.github.xiaou61.plugento.kernel.api.tool.ToolInvocationContext;
import io.github.xiaou61.plugento.kernel.api.tool.ToolProvider;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;

/**
 * 把网关登记的 MCP Server 包装成 ToolProvider：工具名加 {@code {extensionId}__} 前缀，
 * 按插件清单 mcp.tools 白名单过滤，调用经 McpGatewayClient 透传到网关数据面。
 */
public class GatewayMcpToolProvider implements ToolProvider {

    private final McpGatewayClient gatewayClient;
    private final String extensionId;
    private final String serverRef;
    private final Set<String> allowedTools;
    private volatile List<ToolDescriptor> cachedTools;

    public GatewayMcpToolProvider(McpGatewayClient gatewayClient, String extensionId, String serverRef,
            List<String> tools) {
        this.gatewayClient = gatewayClient;
        this.extensionId = extensionId;
        this.serverRef = serverRef;
        this.allowedTools = tools == null ? Set.of() : Set.copyOf(tools);
    }

    @Override
    public synchronized void reset() {
        cachedTools = null;
    }

    @Override
    public List<ToolDescriptor> listTools() {
        List<ToolDescriptor> current = cachedTools;
        if (current != null) {
            return current;
        }
        synchronized (this) {
            if (cachedTools != null) {
                return cachedTools;
            }
            List<McpToolDefinition> remoteTools = gatewayClient.listTools(serverRef);
            List<ToolDescriptor> mapped = new ArrayList<>();
            for (McpToolDefinition tool : remoteTools) {
                if (!allowedTools.isEmpty() && !allowedTools.contains(tool.name())) {
                    continue;
                }
                mapped.add(new ToolDescriptor(
                        extensionId + "__" + tool.name(),
                        tool.description(),
                        tool.inputSchemaJson(),
                        tool.readOnly(),
                        tool.destructive(),
                        extensionId));
            }
            cachedTools = List.copyOf(mapped);
            return cachedTools;
        }
    }

    @Override
    public ToolResult invoke(String toolName, String argumentsJson) {
        return invoke(toolName, argumentsJson, null);
    }

    @Override
    public ToolResult invoke(String toolName, String argumentsJson, ToolInvocationContext context) {
        String prefix = extensionId + "__";
        if (toolName == null || !toolName.startsWith(prefix)) {
            throw new IllegalArgumentException("工具不属于当前插件：" + toolName);
        }
        String localName = toolName.substring(prefix.length());
        if (!allowedTools.isEmpty() && !allowedTools.contains(localName)) {
            throw new IllegalArgumentException("工具不在插件 mcp.tools 白名单内：" + toolName);
        }
        McpGatewayCallRequest request = new McpGatewayCallRequest(
                serverRef,
                localName,
                argumentsJson,
                context == null ? 0L : context.workspaceId(),
                context == null ? null : context.sessionId(),
                context == null ? 0L : context.runId(),
                context == null ? "" : context.toolCallId(),
                context == null ? null : context.userId(),
                context == null ? null : context.userToken());
        McpCallResult result = gatewayClient.callTool(request);
        return new ToolResult(null, result.content(), result.error(), result.artifacts());
    }
}
