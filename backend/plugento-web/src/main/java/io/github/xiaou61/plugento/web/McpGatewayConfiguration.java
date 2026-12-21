package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayClient;
import io.github.xiaou61.plugento.kernel.api.module.ModuleDescriptor;
import io.github.xiaou61.plugento.kernel.api.module.PlatformModule;
import java.util.List;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/** MCP 网关管理代理装配：只有 plugento.mcp-gateway.enabled=true 时注册能力与代理。 */
@Configuration(proxyBeanMethods = false)
@ConditionalOnProperty(prefix = "plugento.mcp-gateway", name = "enabled", havingValue = "true")
@EnableConfigurationProperties(McpGatewayProperties.class)
public class McpGatewayConfiguration {

    @Bean
    PlatformModule mcpGatewayPlatformModule() {
        return () -> new ModuleDescriptor("mcp-gateway", "MCP 网关",
                "MCP 网关（Go 服务：MCP Server 登记、stdio/HTTP 托管代理、凭据注入与调用日志）",
                List.of("mcp-gateway"), List.of("mcp-gateway"), List.of());
    }

    @Bean
    McpGatewayClient mcpGatewayClient(McpGatewayProperties properties) {
        return new HttpMcpGatewayClient(properties);
    }
}
