package io.github.xiaou61.plugento.web;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

/**
 * MCP 网关管理代理：管理员携带系统 Cookie 会话访问 {@code /api/v1/admin/mcp-gateway/**}，
 * 由后端校验 ADMIN 角色并注入内部 {@code PLUGENTO_MCP_GATEWAY_TOKEN} 后转发到内网 Go 网关
 * {@code /admin/api/**}；浏览器不接触网关内部 Token。
 */
@RestController
@RequestMapping("/api/v1/admin/mcp-gateway")
@ConditionalOnProperty(prefix = "plugento.mcp-gateway", name = "enabled", havingValue = "true")
public class McpGatewayAdminProxyController {

    private static final Logger log = LoggerFactory.getLogger(McpGatewayAdminProxyController.class);
    private static final String PREFIX = "/api/v1/admin/mcp-gateway";
    private static final int MAX_BODY_BYTES = 2 * 1024 * 1024;

    private final McpGatewayProperties properties;
    private final HttpClient http;

    public McpGatewayAdminProxyController(McpGatewayProperties properties) {
        this.properties = properties;
        this.http = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(3))
                .followRedirects(HttpClient.Redirect.NEVER)
                .build();
    }

    @RequestMapping(value = "/**", method = RequestMethod.GET)
    public void proxyGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
        String rest = restPath(request);
        if (!allowedPath(rest)) {
            writeError(response, HttpServletResponse.SC_NOT_FOUND, "接口不存在");
            return;
        }
        proxyJson(request, response, rest);
    }

    @AuditAction(action = "mcp-gateway.config", description = "修改 MCP 网关配置", targetType = "mcp-gateway")
    @RequestMapping(value = "/**", method = {RequestMethod.POST, RequestMethod.PATCH, RequestMethod.DELETE})
    public void proxyWrite(HttpServletRequest request, HttpServletResponse response) throws IOException {
        String rest = restPath(request);
        if (!allowedPath(rest)) {
            writeError(response, HttpServletResponse.SC_NOT_FOUND, "接口不存在");
            return;
        }
        proxyJson(request, response, rest);
    }

    private void proxyJson(HttpServletRequest request, HttpServletResponse response, String rest) throws IOException {
        byte[] body = readBody(request);
        if (body == null) {
            writeError(response, HttpServletResponse.SC_REQUEST_ENTITY_TOO_LARGE, "请求体过大");
            return;
        }
        HttpRequest.Builder builder = HttpRequest.newBuilder(targetUri(request, rest))
                .timeout(Duration.ofSeconds(180));
        String contentType = request.getContentType();
        builder.header("Content-Type", contentType == null || contentType.isBlank()
                ? "application/json" : contentType);
        String accept = request.getHeader("Accept");
        builder.header("Accept", accept == null || accept.isBlank() ? "application/json" : accept);
        if (!properties.token().isBlank()) {
            builder.header("Authorization", "Bearer " + properties.token());
        }
        HttpRequest.BodyPublisher publisher = body.length == 0
                ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofByteArray(body);
        builder.method(request.getMethod(), publisher);
        try {
            HttpResponse<byte[]> upstream = http.send(builder.build(), HttpResponse.BodyHandlers.ofByteArray());
            response.setStatus(upstream.statusCode());
            response.setContentType(upstream.headers().firstValue("Content-Type")
                    .orElse("application/json; charset=utf-8"));
            byte[] responseBody = upstream.body();
            if (responseBody != null && responseBody.length > 0) {
                response.getOutputStream().write(responseBody);
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            writeError(response, HttpServletResponse.SC_BAD_GATEWAY, "MCP 网关请求被中断");
        } catch (IOException | RuntimeException e) {
            log.warn("mcp gateway admin proxy failed: {}", e.toString());
            writeError(response, HttpServletResponse.SC_BAD_GATEWAY, "MCP 网关暂不可用");
        }
    }

    private byte[] readBody(HttpServletRequest request) throws IOException {
        byte[] raw = request.getInputStream().readAllBytes();
        return raw.length > MAX_BODY_BYTES ? null : raw;
    }

    private String restPath(HttpServletRequest request) {
        String uri = request.getRequestURI();
        String context = request.getContextPath() == null ? "" : request.getContextPath();
        String fullPrefix = context + PREFIX;
        String rest = uri.startsWith(fullPrefix) ? uri.substring(fullPrefix.length()) : "";
        while (rest.startsWith("/")) {
            rest = rest.substring(1);
        }
        while (rest.endsWith("/")) {
            rest = rest.substring(0, rest.length() - 1);
        }
        return rest;
    }

    private static boolean allowedPath(String rest) {
        if (rest.contains("..")) {
            return false;
        }
        return rest.equals("overview")
                || rest.equals("servers") || rest.startsWith("servers/")
                || rest.equals("calls") || rest.startsWith("calls/");
    }

    private URI targetUri(HttpServletRequest request, String rest) {
        String query = request.getQueryString();
        String suffix = query == null || query.isBlank() ? "" : "?" + query;
        return URI.create(properties.baseUrl() + "/admin/api/" + rest + suffix);
    }

    private static void writeError(HttpServletResponse response, int status, String message) throws IOException {
        response.setStatus(status);
        response.setContentType("application/json; charset=utf-8");
        String body = "{\"error\":\"" + message.replace("\"", "\\\"") + "\"}";
        response.getOutputStream().write(body.getBytes(StandardCharsets.UTF_8));
    }
}
