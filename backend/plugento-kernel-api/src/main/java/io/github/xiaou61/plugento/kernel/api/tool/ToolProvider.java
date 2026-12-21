package io.github.xiaou61.plugento.kernel.api.tool;

import io.github.xiaou61.plugento.kernel.api.core.ToolDescriptor;
import io.github.xiaou61.plugento.kernel.api.core.ToolResult;
import java.util.List;

/** 工具提供者槽位契约：MCP、原生 SDK 工具、OpenAPI 工具都实现它。 */
public interface ToolProvider {

    List<ToolDescriptor> listTools();

    ToolResult invoke(String toolName, String argumentsJson);

    /** 带 Run 上下文的调用入口；默认退回无上下文版本，网关型提供者覆盖以透传 runId 等。 */
    default ToolResult invoke(String toolName, String argumentsJson, ToolInvocationContext context) {
        return invoke(toolName, argumentsJson);
    }

    /** 配置或实现变更后丢弃已有会话/缓存，下次调用重新建立；无状态实现无需覆盖。 */
    default void reset() {}
}
