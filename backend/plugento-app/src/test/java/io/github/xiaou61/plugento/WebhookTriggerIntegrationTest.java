package io.github.xiaou61.plugento;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.ActiveProfiles;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "plugento.webhook-trigger.min-interval-seconds=60")
@ActiveProfiles("test")
class WebhookTriggerIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @LocalServerPort
    int port;

    private final HttpClient http = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .build();

    @Test
    @DisplayName("Webhook 触发器：创建返回 token 一次、公开入口无需登录、停用后 404")
    void webhookTriggerFlow() throws Exception {
        String token = login();
        HttpResponse<String> session = send("POST", "/api/v1/sessions", Map.of("title", "Webhook 测试"), token);
        assertThat(session.statusCode()).isEqualTo(200);
        long sessionId = JSON.readTree(session.body()).get("id").asLong();

        long triggerId = 0;
        try {
            Map<String, Object> input = new LinkedHashMap<>();
            input.put("name", "订单事件");
            input.put("sessionId", sessionId);
            input.put("prompt", "处理订单事件");
            HttpResponse<String> created = send("POST", "/api/v1/admin/webhook-triggers", input, token);
            assertThat(created.statusCode()).isEqualTo(200);
            JsonNode createdNode = JSON.readTree(created.body());
            triggerId = createdNode.get("trigger").get("id").asLong();
            String webhookToken = createdNode.get("token").asText();
            assertThat(webhookToken).startsWith("wht_");
            assertThat(createdNode.get("trigger").path("tokenPrefix").asText()).isNotBlank();

            HttpResponse<String> page = send("GET", "/api/v1/admin/webhook-triggers?page=1&size=20", null, token);
            assertThat(page.statusCode()).isEqualTo(200);
            assertThat(page.body()).contains("订单事件").doesNotContain(webhookToken);

            HttpResponse<String> fired = send("POST", "/api/v1/triggers/webhook/" + webhookToken,
                    Map.of("event", "order.created"), null);
            assertThat(fired.statusCode()).isEqualTo(200);
            assertThat(JSON.readTree(fired.body()).get("runId").asLong()).isPositive();

            HttpResponse<String> fireLogs = send("GET",
                    "/api/v1/admin/audit-logs?page=1&size=10&action=webhook-trigger.fire", null, token);
            assertThat(fireLogs.statusCode()).isEqualTo(200);
            assertThat(fireLogs.body()).contains("webhook-trigger.fire").doesNotContain(webhookToken);

            HttpResponse<String> throttled = send("POST", "/api/v1/triggers/webhook/" + webhookToken, Map.of(), null);
            assertThat(throttled.statusCode()).isEqualTo(429);

            HttpResponse<String> missing = send("POST", "/api/v1/triggers/webhook/not-a-token", Map.of(), null);
            assertThat(missing.statusCode()).isEqualTo(404);

            assertThat(send("PATCH", "/api/v1/admin/webhook-triggers/" + triggerId, Map.of("enabled", false), token)
                    .statusCode()).isEqualTo(200);
            assertThat(send("POST", "/api/v1/triggers/webhook/" + webhookToken, Map.of(), null).statusCode())
                    .isEqualTo(404);

            HttpResponse<String> logs = send("GET",
                    "/api/v1/admin/audit-logs?page=1&size=10&action=webhook-trigger.create", null, token);
            assertThat(logs.statusCode()).isEqualTo(200);
            assertThat(logs.body()).contains("webhook-trigger.create").contains("订单事件");

            assertThat(send("DELETE", "/api/v1/admin/webhook-triggers/" + triggerId, null, token).statusCode())
                    .isEqualTo(204);
            triggerId = 0;
        } finally {
            if (triggerId != 0) {
                send("DELETE", "/api/v1/admin/webhook-triggers/" + triggerId, null, token);
            }
            send("DELETE", "/api/v1/sessions/" + sessionId, null, token);
        }
    }

    private String login() throws Exception {
        HttpResponse<String> response = send("POST", "/api/v1/auth/login",
                Map.of("username", "admin", "password", "plugento-dev"), null);
        assertThat(response.statusCode()).isEqualTo(200);
        return response.headers().firstValue("Set-Cookie").orElseThrow().split(";", 2)[0];
    }

    private HttpResponse<String> send(String method, String path, Object body, String token) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path))
                .timeout(Duration.ofSeconds(20));
        if (body != null) {
            builder.header("Content-Type", "application/json");
            builder.method(method, HttpRequest.BodyPublishers.ofString(JSON.writeValueAsString(body)));
        } else {
            builder.method(method, HttpRequest.BodyPublishers.noBody());
        }
        if (token != null) {
            builder.header("Cookie", token);
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }
}
