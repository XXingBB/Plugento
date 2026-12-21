package io.github.xiaou61.plugento.kernel.api.tool;

/** 一次工具调用的运行上下文（供网关型工具提供者透传 runId / workspaceId / 用户身份等）。 */
public record ToolInvocationContext(long workspaceId, Long sessionId, long runId, String toolCallId,
        Long userId, String userToken) {

    public ToolInvocationContext(long workspaceId, Long sessionId, long runId, String toolCallId) {
        this(workspaceId, sessionId, runId, toolCallId, null, null);
    }
}
