package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.common.util.AuditChanges;
import io.github.xiaou61.plugento.common.util.Digests;
import io.github.xiaou61.plugento.common.util.Json;
import io.github.xiaou61.plugento.kernel.api.admin.WebhookTriggerApi;
import io.github.xiaou61.plugento.kernel.api.admin.AuditLogApi;
import io.github.xiaou61.plugento.kernel.api.chat.ChatApi;
import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.chat.RateLimitException;
import io.github.xiaou61.plugento.kernel.api.chat.RunView;
import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import io.github.xiaou61.plugento.kernel.persistence.SessionMapper;
import io.github.xiaou61.plugento.kernel.persistence.WebhookTriggerMapper;
import io.github.xiaou61.plugento.kernel.persistence.WebhookTriggerRow;
import java.security.SecureRandom;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/** Webhook 事件触发器：token 公开入口 + 管理端 CRUD；触发时以创建者身份向绑定会话 startRun。 */
@Service
public class WebhookTriggerService implements WebhookTriggerApi {

    private static final SecureRandom RANDOM = new SecureRandom();

    private final WebhookTriggerMapper mapper;
    private final SessionMapper sessionMapper;
    private final ChatApi chatApi;
    private final AuditLogApi auditLogApi;
    private final long minIntervalSeconds;

    public WebhookTriggerService(WebhookTriggerMapper mapper, SessionMapper sessionMapper, ChatApi chatApi,
            AuditLogApi auditLogApi,
            @Value("${plugento.webhook-trigger.min-interval-seconds:1}") long minIntervalSeconds) {
        this.mapper = mapper;
        this.sessionMapper = sessionMapper;
        this.chatApi = chatApi;
        this.auditLogApi = auditLogApi;
        this.minIntervalSeconds = Math.max(0, minIntervalSeconds);
    }

    @Override
    public PageResult<WebhookTriggerView> list(long workspaceId, PageQuery query) {
        List<WebhookTriggerView> items = mapper.listByWorkspace(workspaceId).stream().map(this::toView).toList();
        return PageResult.slice(items, query);
    }

    @Override
    @Transactional
    public WebhookTriggerCreateResult create(long workspaceId, long userId, WebhookTriggerInput input) {
        if (input == null) {
            throw new IllegalArgumentException("请求体不能为空");
        }
        String name = requireText(input.name(), "name", 100);
        String prompt = requireText(input.prompt(), "prompt", 10000);
        Long sessionId = input.sessionId();
        if (sessionId == null) {
            throw new IllegalArgumentException("sessionId 不能为空");
        }
        if (sessionMapper.findOwned(sessionId, workspaceId, userId).isEmpty()) {
            throw new NotFoundException("会话不存在：" + sessionId);
        }
        String token = newToken();
        Instant now = Instant.now();
        WebhookTriggerRow row = new WebhookTriggerRow();
        row.workspaceId = workspaceId;
        row.name = name;
        row.tokenHash = Digests.sha256Hex(token);
        row.tokenPrefix = token.substring(0, 12);
        row.sessionId = sessionId;
        row.prompt = prompt;
        row.enabled = input.enabled() == null || input.enabled();
        row.createdBy = userId;
        row.createdAt = now;
        row.updatedAt = now;
        mapper.insert(row);
        Map<String, Object> after = snapshot(row);
        after.put("id", row.id);
        AuditChanges.record(null, after);
        return new WebhookTriggerCreateResult(toView(row), token);
    }

    @Override
    @Transactional
    public WebhookTriggerView update(long workspaceId, long id, WebhookTriggerInput input) {
        if (input == null) {
            throw new IllegalArgumentException("请求体不能为空");
        }
        WebhookTriggerRow row = mapper.find(id, workspaceId)
                .orElseThrow(() -> new NotFoundException("Webhook 触发器不存在：" + id));
        Map<String, Object> before = snapshot(row);
        if (input.name() != null) {
            row.name = requireText(input.name(), "name", 100);
        }
        if (input.prompt() != null) {
            row.prompt = requireText(input.prompt(), "prompt", 10000);
        }
        if (input.sessionId() != null) {
            if (sessionMapper.findOwned(input.sessionId(), workspaceId, row.createdBy).isEmpty()) {
                throw new NotFoundException("会话不存在：" + input.sessionId());
            }
            row.sessionId = input.sessionId();
        }
        if (input.enabled() != null) {
            row.enabled = input.enabled();
        }
        row.updatedAt = Instant.now();
        mapper.update(row);
        AuditChanges.record(before, snapshot(row));
        return toView(row);
    }

    @Override
    @Transactional
    public void delete(long workspaceId, long id) {
        WebhookTriggerRow row = mapper.find(id, workspaceId)
                .orElseThrow(() -> new NotFoundException("Webhook 触发器不存在：" + id));
        mapper.delete(id, workspaceId);
        AuditChanges.record(snapshot(row), null);
    }

    /** 公开入口：按 token 哈希查找并触发；token 原文不落库。不要包事务：startRun 需先看到已提交的 Run 行。 */
    @Override
    public WebhookTriggerRunResult trigger(String token, Map<String, Object> payload) {
        if (token == null || token.isBlank()) {
            throw new NotFoundException("Webhook 触发器不存在或已停用");
        }
        WebhookTriggerRow row = mapper.findByTokenHash(Digests.sha256Hex(token))
                .orElseThrow(() -> new NotFoundException("Webhook 触发器不存在或已停用"));
        if (row.enabled == null || !row.enabled) {
            throw new NotFoundException("Webhook 触发器不存在或已停用");
        }
        if (minIntervalSeconds > 0 && row.lastTriggeredAt != null
                && Duration.between(row.lastTriggeredAt, Instant.now()).getSeconds() < minIntervalSeconds) {
            throw new RateLimitException("Webhook 触发过于频繁，请稍后再试");
        }
        String prompt = row.prompt;
        if (payload != null && !payload.isEmpty()) {
            prompt = prompt + "\n\n[Webhook 事件]\n" + Json.stringify(payload);
        }
        try {
            RunView run = chatApi.startRun(row.workspaceId, row.createdBy, row.sessionId, prompt, List.of(), null);
            mapper.markTriggered(row.id, Instant.now(), null, Instant.now());
            recordFireAudit(row, true, null);
            return new WebhookTriggerRunResult(run.id(), run.status());
        } catch (RuntimeException e) {
            String message = e.getMessage() == null ? e.getClass().getSimpleName() : e.getMessage();
            mapper.markTriggered(row.id, Instant.now(), message.length() > 1000 ? message.substring(0, 1000) : message,
                    Instant.now());
            recordFireAudit(row, false, message);
            throw e;
        }
    }

    /** 公开入口没有登录 principal，由服务层手动记录审计；不记录 URL token 原文。 */
    private void recordFireAudit(WebhookTriggerRow row, boolean success, String errorMessage) {
        auditLogApi.record(new AuditLogApi.AuditLogEntry(
                row.workspaceId, row.createdBy, null, null, null,
                "webhook-trigger.fire", "Webhook 触发器触发", "POST",
                "/api/v1/triggers/webhook/{token}", "webhook-trigger", String.valueOf(row.id),
                success ? 200 : 500, success, errorMessage,
                null, null, null, null));
    }

    private WebhookTriggerView toView(WebhookTriggerRow row) {
        return new WebhookTriggerView(
                row.id,
                row.name,
                row.tokenPrefix,
                row.sessionId,
                row.prompt,
                row.enabled == null || row.enabled,
                row.createdBy,
                row.lastTriggeredAt,
                row.lastError,
                row.createdAt,
                row.updatedAt);
    }

    private static String newToken() {
        byte[] bytes = new byte[32];
        RANDOM.nextBytes(bytes);
        return "wht_" + Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private static String requireText(String value, String field, int maxLength) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(field + " 不能为空");
        }
        String trimmed = value.trim();
        if (trimmed.length() > maxLength) {
            throw new IllegalArgumentException(field + " 长度不能超过 " + maxLength);
        }
        return trimmed;
    }

    private static Map<String, Object> snapshot(WebhookTriggerRow row) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("name", row.name);
        out.put("sessionId", row.sessionId);
        out.put("prompt", row.prompt);
        out.put("enabled", row.enabled);
        return out;
    }
}
