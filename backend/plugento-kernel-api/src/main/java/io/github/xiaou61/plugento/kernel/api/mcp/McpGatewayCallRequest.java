package io.github.xiaou61.plugento.kernel.api.mcp;

/** 一次经 MCP 网关执行的 tools/call 所需上下文。 */
public record McpGatewayCallRequest(
        String serverRef,
        String tool,
        String argumentsJson,
        long workspaceId,
        Long sessionId,
        long runId,
        String toolCallId) {

    public McpGatewayCallRequest {
        argumentsJson = argumentsJson == null || argumentsJson.isBlank() ? "{}" : argumentsJson;
        toolCallId = toolCallId == null ? "" : toolCallId;
    }
}
