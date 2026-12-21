package io.github.xiaou61.plugento;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.xiaou61.plugento.kernel.api.core.ChatMessage;
import io.github.xiaou61.plugento.kernel.api.core.ToolCall;
import io.github.xiaou61.plugento.kernel.api.core.ToolDescriptor;
import io.github.xiaou61.plugento.kernel.api.model.ModelChunk;
import io.github.xiaou61.plugento.kernel.api.model.ModelEndpoint;
import io.github.xiaou61.plugento.kernel.api.model.ModelProvider;
import io.github.xiaou61.plugento.kernel.api.model.ModelRequest;
import io.github.xiaou61.plugento.kernel.api.slot.SlotType;
import io.github.xiaou61.plugento.kernel.slot.SlotRegistry;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.Consumer;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.ActiveProfiles;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** Agent 级插件工具范围：模型可见工具按 pluginKeys 过滤，越权工具调用在 ToolGateway 被拒绝。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@ActiveProfiles("test")
class AgentPluginScopeIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @LocalServerPort
    int port;

    @Autowired
    SlotRegistry slotRegistry;

    private final HttpClient http = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .build();

    private final AtomicReference<List<String>> firstStepTools = new AtomicReference<>();
    private final AtomicReference<List<String>> toolResults = new AtomicReference<>(List.of());
    private volatile boolean requestDisallowedTool;

    @BeforeEach
    void registerStubModel() {
        firstStepTools.set(null);
        toolResults.set(List.of());
        requestDisallowedTool = false;
        slotRegistry.register(SlotType.MODEL_PROVIDER, "scope-test-stub", ModelProvider.class, new ModelProvider() {
            @Override
            public void stream(ModelRequest request, ModelEndpoint endpoint, Consumer<ModelChunk> onChunk) {
                if (firstStepTools.get() == null) {
                    firstStepTools.set(request.tools().stream().map(ToolDescriptor::name).toList());
                }
                List<String> results = request.messages().stream()
                        .filter(message -> "tool".equals(message.role()))
                        .map(ChatMessage::content)
                        .toList();
                if (requestDisallowedTool && results.isEmpty()) {
                    onChunk.accept(new ModelChunk("", List.of(new ToolCall(
                            "call_scope", "excel__list_sheets", "{\"path\":\"/tmp/not-exist.xlsx\"}")), true, 5, 5));
                    return;
                }
                toolResults.set(results);
                onChunk.accept(new ModelChunk("完成", List.of(), false, null, null));
                onChunk.accept(new ModelChunk("", List.of(), true, 3, 2));
            }
        });
    }

    @Test
    @DisplayName("pluginKeys=[]：不向模型暴露插件工具，伪造工具调用返回 TOOL_NOT_ALLOWED")
    void emptyPluginKeysHidesAndDeniesTools() throws Exception {
        String access = login();
        long agentId = createAgent(access, "无插件范围 Agent " + System.nanoTime(), List.of());
        try {
            requestDisallowedTool = true;
            JsonNode result = runConversation(access, agentId);
            assertThat(firstStepTools.get()).noneMatch(name -> name.startsWith("excel__"));
            assertThat(firstStepTools.get()).noneMatch(name -> name.startsWith("text-tools__"));
            assertThat(toolResults.get()).anyMatch(content -> content.contains("TOOL_NOT_ALLOWED"));
            assertThat(result.get("status").asText()).isEqualTo("COMPLETED");
        } finally {
            deleteAgentAndSession(access, agentId, resultSessionId);
        }
    }

    @Test
    @DisplayName("pluginKeys=[excel]：仅暴露 excel 插件工具，不暴露其他插件")
    void explicitPluginKeysLimitsTools() throws Exception {
        String access = login();
        long agentId = createAgent(access, "仅 Excel 插件 Agent " + System.nanoTime(), List.of("excel"));
        try {
            requestDisallowedTool = false;
            JsonNode result = runConversation(access, agentId);
            assertThat(firstStepTools.get()).contains("excel__list_sheets", "excel__diff_tables");
            assertThat(firstStepTools.get()).noneMatch(name -> name.startsWith("text-tools__"));
            assertThat(result.get("status").asText()).isEqualTo("COMPLETED");
        } finally {
            deleteAgentAndSession(access, agentId, resultSessionId);
        }
    }

    private long resultSessionId;

    private String login() throws Exception {
        HttpResponse<String> login = postJson("/api/v1/auth/login",
                Map.of("username", "admin", "password", "plugento-dev"), null);
        assertThat(login.statusCode()).isEqualTo(200);
        return login.headers().firstValue("Set-Cookie").orElseThrow().split(";", 2)[0];
    }

    private long createAgent(String access, String name, List<String> pluginKeys) throws Exception {
        HttpResponse<String> created = postJson("/api/v1/agent-profiles", Map.of(
                "name", name,
                "systemPrompt", "你是范围测试 Agent",
                "icon", "🧪",
                "category", "研发",
                "skillKeys", List.of(),
                "pluginKeys", pluginKeys), access);
        assertThat(created.statusCode()).isEqualTo(200);
        JsonNode json = JSON.readTree(created.body());
        assertThat(json.path("pluginKeys").toString()).isEqualTo(JSON.writeValueAsString(pluginKeys));
        return json.get("id").asLong();
    }

    private JsonNode runConversation(String access, long agentId) throws Exception {
        HttpResponse<String> session = postJson("/api/v1/sessions",
                Map.of("title", "范围测试会话", "agentProfileId", agentId), access);
        assertThat(session.statusCode()).isEqualTo(200);
        long sessionId = JSON.readTree(session.body()).get("id").asLong();
        resultSessionId = sessionId;

        HttpResponse<String> started = postJson("/api/v1/sessions/" + sessionId + "/runs",
                Map.of("content", "你好"), access);
        assertThat(started.statusCode()).isEqualTo(200);
        long runId = JSON.readTree(started.body()).get("id").asLong();

        HttpResponse<String> sse = get("/api/v1/runs/" + runId + "/events?afterSeq=0", access);
        assertThat(sse.statusCode()).isEqualTo(200);
        assertThat(sse.body()).contains("event:run.finished");

        HttpResponse<String> run = get("/api/v1/runs/" + runId, access);
        assertThat(run.statusCode()).isEqualTo(200);
        return JSON.readTree(run.body());
    }

    private void deleteAgentAndSession(String access, long agentId, Long sessionId) throws Exception {
        if (sessionId != null) {
            delete("/api/v1/sessions/" + sessionId, access);
        }
        delete("/api/v1/agent-profiles/" + agentId, access);
    }

    private HttpResponse<String> postJson(String path, Object body, String token) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path))
                .timeout(Duration.ofSeconds(20))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(JSON.writeValueAsString(body)));
        if (token != null) {
            builder.header("Cookie", token);
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> get(String path, String token) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20)).GET();
        if (token != null) {
            builder.header("Cookie", token);
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> delete(String path, String token) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20)).DELETE();
        if (token != null) {
            builder.header("Cookie", token);
        }
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private URI uri(String path) {
        return URI.create("http://127.0.0.1:" + port + path);
    }
}
