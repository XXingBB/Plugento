package io.github.xiaou61.plugento.web;

import org.springframework.boot.context.properties.ConfigurationProperties;

/** MCP 网关管理代理配置（前缀 plugento.mcp-gateway）；默认关闭。 */
@ConfigurationProperties(prefix = "plugento.mcp-gateway")
public record McpGatewayProperties(Boolean enabled, String baseUrl, String token) {

    public McpGatewayProperties {
        enabled = Boolean.TRUE.equals(enabled);
        baseUrl = baseUrl == null || baseUrl.isBlank() ? "http://127.0.0.1:9100" : trim(baseUrl.trim());
        token = token == null ? "" : token.trim();
    }

    private static String trim(String value) {
        String result = value;
        while (result.endsWith("/")) {
            result = result.substring(0, result.length() - 1);
        }
        return result;
    }
}
