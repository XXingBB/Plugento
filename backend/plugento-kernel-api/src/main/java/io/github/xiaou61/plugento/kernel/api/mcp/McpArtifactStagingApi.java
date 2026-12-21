package io.github.xiaou61.plugento.kernel.api.mcp;

/** MCP 网关产物上传回调的落盘端口：把上传内容写入产出暂存区并返回相对引用，供 ArtifactCollector 收集。 */
public interface McpArtifactStagingApi {

    record StagedArtifact(String file, String name) {}

    StagedArtifact stage(long workspaceId, Long sessionId, long runId, String toolCallId,
            String name, String contentType, byte[] content);
}
