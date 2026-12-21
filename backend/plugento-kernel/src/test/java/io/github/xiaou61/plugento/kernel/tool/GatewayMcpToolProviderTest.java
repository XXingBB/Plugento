package io.github.xiaou61.plugento.kernel.tool;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import io.github.xiaou61.plugento.kernel.api.core.ArtifactRef;
import io.github.xiaou61.plugento.kernel.api.core.ToolDescriptor;
import io.github.xiaou61.plugento.kernel.api.core.ToolResult;
import io.github.xiaou61.plugento.kernel.api.mcp.McpCallResult;
import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayCallRequest;
import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayClient;
import io.github.xiaou61.plugento.kernel.api.mcp.McpToolDefinition;
import io.github.xiaou61.plugento.kernel.api.tool.ToolInvocationContext;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class GatewayMcpToolProviderTest {

    private static final class FakeGatewayClient implements McpGatewayClient {
        final AtomicInteger listCalls = new AtomicInteger();
        final AtomicReference<McpGatewayCallRequest> lastRequest = new AtomicReference<>();

        @Override
        public List<McpToolDefinition> listTools(String serverRef) {
            listCalls.incrementAndGet();
            return List.of(
                    new McpToolDefinition("echo", "回显", "{}", true, false),
                    new McpToolDefinition("write", "写入", "{}", false, true));
        }

        @Override
        public McpCallResult callTool(McpGatewayCallRequest request) {
            lastRequest.set(request);
            return new McpCallResult("ok:" + request.tool(), false,
                    List.of(new ArtifactRef("gateway-1/abc__out.txt", "out.txt")));
        }
    }

    @Test
    @DisplayName("网关工具提供者：前缀、白名单过滤、上下文透传与结果转换")
    void mapsToolsAndPassesContext() {
        FakeGatewayClient client = new FakeGatewayClient();
        GatewayMcpToolProvider provider = new GatewayMcpToolProvider(client, "excel", "excel-mcp", List.of("echo"));

        List<ToolDescriptor> tools = provider.listTools();
        assertThat(tools).extracting(ToolDescriptor::name).containsExactly("excel__echo");
        assertThat(tools.get(0).origin()).isEqualTo("excel");
        assertThat(tools.get(0).readOnly()).isTrue();
        assertThat(client.listCalls.get()).isEqualTo(1);
        provider.listTools();
        assertThat(client.listCalls.get()).isEqualTo(1);

        assertThatThrownBy(() -> provider.invoke("excel__write", "{}"))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("白名单");
        assertThatThrownBy(() -> provider.invoke("other__echo", "{}"))
                .isInstanceOf(IllegalArgumentException.class);

        ToolResult result = provider.invoke("excel__echo", "{\"text\":\"hi\"}",
                new ToolInvocationContext(7L, 8L, 9L, "call-1"));
        assertThat(result.error()).isFalse();
        assertThat(result.content()).isEqualTo("ok:echo");
        assertThat(result.artifacts()).containsExactly(new ArtifactRef("gateway-1/abc__out.txt", "out.txt"));
        McpGatewayCallRequest request = client.lastRequest.get();
        assertThat(request.serverRef()).isEqualTo("excel-mcp");
        assertThat(request.tool()).isEqualTo("echo");
        assertThat(request.workspaceId()).isEqualTo(7L);
        assertThat(request.sessionId()).isEqualTo(8L);
        assertThat(request.runId()).isEqualTo(9L);
        assertThat(request.toolCallId()).isEqualTo("call-1");

        provider.reset();
        provider.listTools();
        assertThat(client.listCalls.get()).isEqualTo(2);
    }

    @Test
    @DisplayName("网关工具提供者：tools 为空表示不限制，全部工具暴露")
    void exposesAllWhenWildcard() {
        FakeGatewayClient client = new FakeGatewayClient();
        GatewayMcpToolProvider provider = new GatewayMcpToolProvider(client, "excel", "excel-mcp", List.of());
        assertThat(provider.listTools()).extracting(ToolDescriptor::name)
                .containsExactly("excel__echo", "excel__write");
        ToolResult result = provider.invoke("excel__write", "{}");
        assertThat(result.content()).isEqualTo("ok:write");
        McpGatewayCallRequest request = client.lastRequest.get();
        assertThat(request.workspaceId()).isZero();
        assertThat(request.sessionId()).isNull();
        assertThat(request.toolCallId()).isEmpty();
    }
}
