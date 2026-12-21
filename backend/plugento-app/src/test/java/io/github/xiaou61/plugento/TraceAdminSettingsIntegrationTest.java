package io.github.xiaou61.plugento;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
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
class TraceAdminSettingsIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @LocalServerPort
    int port;

    @Autowired
    JdbcTemplate jdbcTemplate;

    private final HttpClient http = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .build();

    @Test
    @DisplayName("管理端可查看/修改追踪采样设置并产生审计，指标字段随设置返回")
    void traceSettingsRoundTrip() throws Exception {
        String token = login();
        HttpResponse<String> before = send("GET", "/api/v1/admin/trace/settings", null, token);
        assertThat(before.statusCode()).isEqualTo(200);
        JsonNode beforeNode = JSON.readTree(before.body());
        assertThat(beforeNode.path("samplingEnabled").asBoolean()).isTrue();
        assertThat(beforeNode.path("samplingRate").asDouble()).isEqualTo(1.0);
        assertThat(beforeNode.has("enqueuedCount")).isTrue();
        assertThat(beforeNode.has("droppedCount")).isTrue();
        assertThat(beforeNode.has("sampledOutCount")).isTrue();
        assertThat(beforeNode.has("lastBatchLatencyMs")).isTrue();
        assertThat(beforeNode.has("averageBatchLatencyMs")).isTrue();

        try {
            HttpResponse<String> updated = send("PUT", "/api/v1/admin/trace/settings",
                    Map.of("samplingEnabled", false, "samplingRate", 0.35), token);
            assertThat(updated.statusCode()).isEqualTo(200);
            JsonNode updatedNode = JSON.readTree(updated.body());
            assertThat(updatedNode.path("samplingEnabled").asBoolean()).isFalse();
            assertThat(updatedNode.path("samplingRate").asDouble()).isEqualTo(0.35);

            HttpResponse<String> after = send("GET", "/api/v1/admin/trace/settings", null, token);
            assertThat(JSON.readTree(after.body()).path("samplingEnabled").asBoolean()).isFalse();
            assertThat(JSON.readTree(after.body()).path("samplingRate").asDouble()).isEqualTo(0.35);
            assertThat(jdbcTemplate.queryForObject(
                    "SELECT COUNT(*) FROM workspace_settings WHERE workspace_id = 0 AND setting_key = 'trace.sampling'",
                    Long.class)).isEqualTo(1L);

            // 模拟另一副本写入共享行：本进程每 2s 轮询应最终应用
            jdbcTemplate.update("""
                    UPDATE workspace_settings SET value_json = ?, updated_at = NOW(3)
                    WHERE workspace_id = 0 AND setting_key = 'trace.sampling'
                    """, "{\"samplingEnabled\":true,\"samplingRate\":0.25}");
            double observed = -1;
            long deadline = System.currentTimeMillis() + 4_000;
            while (System.currentTimeMillis() < deadline) {
                observed = JSON.readTree(send("GET", "/api/v1/admin/trace/settings", null, token).body())
                        .path("samplingRate").asDouble();
                if (Math.abs(observed - 0.25) < 1e-9) break;
                Thread.sleep(200);
            }
            assertThat(observed).isEqualTo(0.25);

            HttpResponse<String> bad = send("PUT", "/api/v1/admin/trace/settings",
                    Map.of("samplingRate", 1.5), token);
            assertThat(bad.statusCode()).isEqualTo(400);

            HttpResponse<String> logs = send("GET",
                    "/api/v1/admin/audit-logs?page=1&size=10&action=trace.settings.update", null, token);
            assertThat(logs.statusCode()).isEqualTo(200);
            assertThat(logs.body()).contains("trace.settings.update").contains("samplingRate");
        } finally {
            send("PUT", "/api/v1/admin/trace/settings",
                    Map.of("samplingEnabled", true, "samplingRate", 1.0), token);
            jdbcTemplate.update(
                    "DELETE FROM workspace_settings WHERE workspace_id = 0 AND setting_key = 'trace.sampling'");
        }
    }

    private String login() throws Exception {
        HttpResponse<String> response = send("POST", "/api/v1/auth/login",
                Map.of("username", "admin", "password", "plugento-dev"), null);
        assertThat(response.statusCode()).isEqualTo(200);
        return response.headers().firstValue("Set-Cookie").orElseThrow().split(";", 2)[0];
    }

    private HttpResponse<String> send(String method, String path, Object body, String token) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20));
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

    private URI uri(String path) {
        return URI.create("http://127.0.0.1:" + port + path);
    }
}
