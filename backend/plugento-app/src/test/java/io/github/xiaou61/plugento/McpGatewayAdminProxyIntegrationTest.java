package io.github.xiaou61.plugento;

import static org.assertj.core.api.Assertions.assertThat;

import com.sun.net.httpserver.HttpServer;
import io.github.xiaou61.plugento.kernel.api.core.ToolDescriptor;
import io.github.xiaou61.plugento.kernel.tool.ToolRegistry;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "plugento.mcp-gateway.enabled=true",
        "plugento.mcp-gateway.token=mcp-gw-test-internal-token"
})
@ActiveProfiles("test")
class McpGatewayAdminProxyIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();
    private static final AtomicReference<String> lastAuth = new AtomicReference<>();
    private static final AtomicReference<String> lastMethod = new AtomicReference<>();
    private static final AtomicReference<String> lastBody = new AtomicReference<>();
    private static final AtomicReference<String> dataPlaneAuth = new AtomicReference<>();
    private static HttpServer fakeGateway;

    @LocalServerPort
    int port;

    @Autowired
    ToolRegistry toolRegistry;

    private final HttpClient http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(5)).build();

    @BeforeAll
    static void startFakeGateway() throws IOException {
        fakeGateway = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        fakeGateway.createContext("/admin/api/overview", exchange -> {
            lastAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            byte[] body = "{\"servers\":2,\"calls\":3,\"source\":\"fake-mcp-gateway\"}"
                    .getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            try (OutputStream out = exchange.getResponseBody()) {
                out.write(body);
            }
        });
        fakeGateway.createContext("/admin/api/servers", exchange -> {
            lastAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            lastMethod.set(exchange.getRequestMethod());
            lastBody.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            byte[] body = "{\"ref\":\"excel-mcp\",\"name\":\"Excel MCP\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            try (OutputStream out = exchange.getResponseBody()) {
                out.write(body);
            }
        });
        fakeGateway.createContext("/admin/api/stream", exchange -> {
            lastAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            exchange.getResponseHeaders().add("Content-Type", "text/event-stream; charset=utf-8");
            exchange.sendResponseHeaders(200, 0);
            try (OutputStream out = exchange.getResponseBody()) {
                out.write("data: {\"type\":\"call.completed\",\"data\":{\"id\":\"1\"}}\n\n"
                        .getBytes(StandardCharsets.UTF_8));
                out.flush();
            }
        });
        fakeGateway.createContext("/v1/mcp/tools/list", exchange -> {
            dataPlaneAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            byte[] body = ("{\"serverRef\":\"excel-mcp\",\"tools\":[{\"name\":\"echo\",\"description\":\"回显\","
                    + "\"inputSchema\":{\"type\":\"object\"},\"readOnly\":true,\"destructive\":false}]}")
                    .getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            try (OutputStream out = exchange.getResponseBody()) {
                out.write(body);
            }
        });
        fakeGateway.start();
    }

    @AfterAll
    static void stopFakeGateway() {
        if (fakeGateway != null) {
            fakeGateway.stop(0);
        }
    }

    @DynamicPropertySource
    static void gatewayProperties(DynamicPropertyRegistry registry) {
        registry.add("plugento.mcp-gateway.base-url",
                () -> "http://127.0.0.1:" + fakeGateway.getAddress().getPort());
    }

    @Test
    @DisplayName("MCP 网关管理代理：能力清单、会话鉴权、内部 Token 注入、写透传与未知路径 404")
    void mcpGatewayAdminProxyFlow() throws Exception {
        HttpResponse<String> anonymous = send("GET", "/api/v1/admin/mcp-gateway/overview", null, null, null);
        assertThat(anonymous.statusCode()).isEqualTo(401);

        String access = login();
        HttpResponse<String> capabilities = send("GET", "/api/v1/capabilities", null, access, null);
        assertThat(capabilities.statusCode()).isEqualTo(200);
        assertThat(capabilities.body()).contains("mcp-gateway");

        lastAuth.set(null);
        HttpResponse<String> overview = send("GET", "/api/v1/admin/mcp-gateway/overview", null, access, null);
        assertThat(overview.statusCode()).as(overview.body()).isEqualTo(200);
        assertThat(overview.body()).contains("fake-mcp-gateway");
        assertThat(lastAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");

        lastMethod.set(null);
        lastBody.set(null);
        HttpResponse<String> created = send("POST", "/api/v1/admin/mcp-gateway/servers",
                Map.of("ref", "excel-mcp", "name", "Excel MCP", "transport", "stdio"), access, "application/json");
        assertThat(created.statusCode()).as(created.body()).isEqualTo(200);
        assertThat(created.body()).contains("excel-mcp");
        assertThat(lastMethod.get()).isEqualTo("POST");
        assertThat(lastBody.get()).contains("\"ref\":\"excel-mcp\"");
        assertThat(lastAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");

        lastMethod.set(null);
        lastBody.set(null);
        HttpResponse<String> oauthSaved = send("PUT", "/api/v1/admin/mcp-gateway/servers/excel-mcp/oauth",
                Map.of("flow", "client_credentials", "tokenUrl", "http://127.0.0.1:9/oauth/token", "clientId", "cid"),
                access, "application/json");
        assertThat(oauthSaved.statusCode()).as(oauthSaved.body()).isEqualTo(200);
        assertThat(lastMethod.get()).isEqualTo("PUT");
        assertThat(lastBody.get()).contains("client_credentials");
        assertThat(lastAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");

        lastAuth.set(null);
        HttpResponse<String> stream = send("GET", "/api/v1/admin/mcp-gateway/stream", null, access, null);
        assertThat(stream.statusCode()).isEqualTo(200);
        assertThat(stream.headers().firstValue("Content-Type").orElse("")).contains("text/event-stream");
        assertThat(stream.body()).contains("call.completed");
        assertThat(lastAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");

        HttpResponse<String> unknown = send("GET", "/api/v1/admin/mcp-gateway/not-allowed", null, access, null);
        assertThat(unknown.statusCode()).isEqualTo(404);
    }

    @Test
    @DisplayName("网关插件安装：经网关校验 tools/list、注册网关工具提供者、产物回调鉴权")
    void gatewayPluginInstallAndArtifactCallback() throws Exception {
        String access = login();
        HttpResponse<String> installed = uploadZip(buildGatewayPluginZip(), "gw-demo.zip", access);
        assertThat(installed.statusCode()).as(installed.body()).isEqualTo(200);
        assertThat(installed.body()).contains("gw-demo").contains("excel-mcp").contains("\"removable\":true");
        assertThat(dataPlaneAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");
        assertThat(toolRegistry.listDescriptors().stream().map(ToolDescriptor::name))
                .contains("gw-demo__echo");

        Map<String, String> fields = Map.of("workspaceId", "1", "runId", "999999", "name", "out.txt");
        assertThat(postCallback(fields, "x".getBytes(StandardCharsets.UTF_8), null).statusCode()).isEqualTo(403);
        assertThat(postCallback(fields, "x".getBytes(StandardCharsets.UTF_8), "wrong-token").statusCode())
                .isEqualTo(403);
        assertThat(postCallback(fields, "x".getBytes(StandardCharsets.UTF_8), "mcp-gw-test-internal-token")
                .statusCode()).isEqualTo(404);

        // 目录加载的本地插件不允许卸载；zip 安装的网关插件可卸载并注销工具
        assertThat(send("DELETE", "/api/v1/extensions/excel", null, access, null).statusCode()).isEqualTo(400);
        assertThat(send("DELETE", "/api/v1/extensions/gw-demo", null, access, null).statusCode()).isEqualTo(204);
        assertThat(toolRegistry.listDescriptors().stream().map(ToolDescriptor::name))
                .doesNotContain("gw-demo__echo");
        assertThat(send("GET", "/api/v1/extensions?page=1&size=50", null, access, null).body())
                .doesNotContain("gw-demo");

        // 从网关目录直接生成清单并接入插件
        dataPlaneAuth.set(null);
        HttpResponse<String> autoInstalled = send("POST", "/api/v1/extensions/gateway", Map.of(
                "id", "gw-auto", "name", "网关目录接入", "description", "从网关选择 Server 生成",
                "serverRef", "excel-mcp", "tools", List.of("echo"), "trustLevel", "community"), access, "application/json");
        assertThat(autoInstalled.statusCode()).as(autoInstalled.body()).isEqualTo(200);
        assertThat(autoInstalled.body()).contains("gw-auto").contains("excel-mcp").contains("removable");
        assertThat(dataPlaneAuth.get()).isEqualTo("Bearer mcp-gw-test-internal-token");
        assertThat(toolRegistry.listDescriptors().stream().map(ToolDescriptor::name))
                .contains("gw-auto__echo");
        assertThat(send("POST", "/api/v1/extensions/gateway", Map.of(
                "id", "gw-auto", "name", "重复", "serverRef", "excel-mcp"), access, "application/json")
                .statusCode()).isEqualTo(400);
        assertThat(send("DELETE", "/api/v1/extensions/gw-auto", null, access, null).statusCode()).isEqualTo(204);
        assertThat(toolRegistry.listDescriptors().stream().map(ToolDescriptor::name))
                .doesNotContain("gw-auto__echo");
    }

    private byte[] buildGatewayPluginZip() throws Exception {
        String manifest = """
                {
                  "apiVersion": "plugento/v1",
                  "id": "gw-demo",
                  "name": "网关示例插件",
                  "version": "0.1.0",
                  "kind": "tool-plugin",
                  "trustLevel": "verified",
                  "mcp": { "transport": "gateway", "serverRef": "excel-mcp", "tools": ["echo"] },
                  "skills": []
                }
                """;
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        try (ZipOutputStream zip = new ZipOutputStream(out)) {
            zip.putNextEntry(new ZipEntry("plugin.json"));
            zip.write(manifest.getBytes(StandardCharsets.UTF_8));
            zip.closeEntry();
        }
        return out.toByteArray();
    }

    private HttpResponse<String> uploadZip(byte[] zipBytes, String fileName, String cookie) throws Exception {
        String boundary = "----plugento-" + System.nanoTime();
        ByteArrayOutputStream body = new ByteArrayOutputStream();
        body.write(("--" + boundary + "\r\n").getBytes(StandardCharsets.UTF_8));
        body.write(("Content-Disposition: form-data; name=\"file\"; filename=\"" + fileName + "\"\r\n")
                .getBytes(StandardCharsets.UTF_8));
        body.write("Content-Type: application/zip\r\n\r\n".getBytes(StandardCharsets.UTF_8));
        body.write(zipBytes);
        body.write(("\r\n--" + boundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
        HttpRequest request = HttpRequest.newBuilder(uri("/api/v1/extensions/install"))
                .timeout(Duration.ofSeconds(30))
                .header("Cookie", cookie)
                .header("Content-Type", "multipart/form-data; boundary=" + boundary)
                .POST(HttpRequest.BodyPublishers.ofByteArray(body.toByteArray()))
                .build();
        return http.send(request, HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> postCallback(Map<String, String> fields, byte[] content, String bearer)
            throws Exception {
        String boundary = "----plugento-" + System.nanoTime();
        ByteArrayOutputStream body = new ByteArrayOutputStream();
        for (Map.Entry<String, String> entry : fields.entrySet()) {
            body.write(("--" + boundary + "\r\n").getBytes(StandardCharsets.UTF_8));
            body.write(("Content-Disposition: form-data; name=\"" + entry.getKey() + "\"\r\n\r\n")
                    .getBytes(StandardCharsets.UTF_8));
            body.write(entry.getValue().getBytes(StandardCharsets.UTF_8));
            body.write("\r\n".getBytes(StandardCharsets.UTF_8));
        }
        body.write(("--" + boundary + "\r\n").getBytes(StandardCharsets.UTF_8));
        body.write("Content-Disposition: form-data; name=\"file\"; filename=\"out.txt\"\r\n".getBytes(StandardCharsets.UTF_8));
        body.write("Content-Type: text/plain\r\n\r\n".getBytes(StandardCharsets.UTF_8));
        body.write(content);
        body.write(("\r\n--" + boundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri("/api/v1/internal/mcp-gateway/artifacts"))
                .timeout(Duration.ofSeconds(30))
                .header("Content-Type", "multipart/form-data; boundary=" + boundary)
                .POST(HttpRequest.BodyPublishers.ofByteArray(body.toByteArray()));
        if (bearer != null) {
            builder.header("Authorization", "Bearer " + bearer);
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private URI uri(String path) {
        return URI.create("http://127.0.0.1:" + port + path);
    }

    private String login() throws Exception {
        HttpResponse<String> login = send("POST", "/api/v1/auth/login",
                Map.of("username", "admin", "password", "plugento-dev"), null, "application/json");
        assertThat(login.statusCode()).isEqualTo(200);
        return login.headers().firstValue("Set-Cookie").orElseThrow().split(";", 2)[0];
    }

    private HttpResponse<String> send(String method, String path, Object body, String token, String contentType)
            throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path))
                .timeout(Duration.ofSeconds(20));
        if (token != null) {
            builder.header("Cookie", token);
        }
        if (body != null) {
            if (contentType != null) {
                builder.header("Content-Type", contentType);
            }
            builder.method(method, HttpRequest.BodyPublishers.ofString(JSON.writeValueAsString(body)));
        } else {
            builder.method(method, HttpRequest.BodyPublishers.noBody());
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }
}
