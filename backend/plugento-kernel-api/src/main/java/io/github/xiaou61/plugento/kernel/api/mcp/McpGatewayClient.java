package io.github.xiaou61.plugento.kernel.api.mcp;

import java.util.List;

/**
 * MCP 网关客户端端口：由可选模块（plugento.mcp-gateway.enabled=true）提供 HTTP 实现，
 * 内核与插件提供者只依赖本接口调用网关数据面。
 */
public interface McpGatewayClient {

    List<McpToolDefinition> listTools(String serverRef);

    /** 带 workspace 上下文拉取工具（用于工作区凭据覆盖场景）；默认忽略 workspace 回退两参实现。 */
    default List<McpToolDefinition> listTools(String serverRef, long workspaceId) {
        return listTools(serverRef);
    }

    McpCallResult callTool(McpGatewayCallRequest request);
}
