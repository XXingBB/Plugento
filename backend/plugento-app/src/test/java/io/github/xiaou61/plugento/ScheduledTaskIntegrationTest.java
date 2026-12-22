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
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.ActiveProfiles;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@ActiveProfiles("test")
class ScheduledTaskIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @LocalServerPort
    int port;

    @Autowired
    JdbcTemplate jdbcTemplate;

    private final HttpClient http = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .build();

    @Test
    @DisplayName("定时触发器 CRUD：cron 校验、nextRunAt、启用状态、审计")
    void scheduledTaskFlow() throws Exception {
        String token = login();
        HttpResponse<String> session = send("POST", "/api/v1/sessions", Map.of("title", "定时任务测试"), token);
        assertThat(session.statusCode()).isEqualTo(200);
        long sessionId = JSON.readTree(session.body()).get("id").asLong();

        long taskId = 0;
        try {
            Map<String, Object> input = new LinkedHashMap<>();
            input.put("name", "每日对账");
            input.put("sessionId", sessionId);
            input.put("cronExpression", "0 9 * * * *");
            input.put("prompt", "请执行每日对账");
            HttpResponse<String> created = send("POST", "/api/v1/admin/scheduled-tasks", input, token);
            assertThat(created.statusCode()).isEqualTo(200);
            JsonNode createdNode = JSON.readTree(created.body());
            taskId = createdNode.get("id").asLong();
            assertThat(createdNode.get("name").asText()).isEqualTo("每日对账");
            assertThat(createdNode.get("enabled").asBoolean()).isTrue();
            assertThat(createdNode.get("nextRunAt").asText()).isNotBlank();

            HttpResponse<String> page = send("GET", "/api/v1/admin/scheduled-tasks?page=1&size=20", null, token);
            assertThat(page.statusCode()).isEqualTo(200);
            assertThat(page.body()).contains("每日对账").contains("0 9 * * * *");

            HttpResponse<String> patched = send("PATCH", "/api/v1/admin/scheduled-tasks/" + taskId,
                    Map.of("enabled", false), token);
            assertThat(patched.statusCode()).isEqualTo(200);
            assertThat(JSON.readTree(patched.body()).get("enabled").asBoolean()).isFalse();

            HttpResponse<String> invalid = send("POST", "/api/v1/admin/scheduled-tasks", Map.of(
                    "name", "坏 cron", "sessionId", sessionId, "cronExpression", "not-a-cron", "prompt", "x"), token);
            assertThat(invalid.statusCode()).isEqualTo(400);
            HttpResponse<String> tooFrequent = send("POST", "/api/v1/admin/scheduled-tasks", Map.of(
                    "name", "太快", "sessionId", sessionId, "cronExpression", "*/5 * * * * *", "prompt", "x"), token);
            assertThat(tooFrequent.statusCode()).isEqualTo(400);
            assertThat(tooFrequent.body()).contains("不能快于调度轮询间隔");

            HttpResponse<String> logs = send("GET",
                    "/api/v1/admin/audit-logs?page=1&size=10&action=scheduled-task.create", null, token);
            assertThat(logs.statusCode()).isEqualTo(200);
            assertThat(logs.body()).contains("scheduled-task.create").contains("每日对账");

            HttpResponse<String> deleted = send("DELETE", "/api/v1/admin/scheduled-tasks/" + taskId, null, token);
            assertThat(deleted.statusCode()).isEqualTo(204);
            taskId = 0;
            assertThat(send("GET", "/api/v1/admin/scheduled-tasks?page=1&size=20", null, token).body())
                    .doesNotContain("每日对账");
        } finally {
            if (taskId != 0) {
                send("DELETE", "/api/v1/admin/scheduled-tasks/" + taskId, null, token);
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
