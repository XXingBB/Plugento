package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.kernel.api.admin.WebhookTriggerApi;
import java.util.Map;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 公开 Webhook 事件入口：无 Cookie，凭 URL 中的 bearer token 触发配置好的会话 Run。 */
@RestController
@RequestMapping("/api/v1/triggers/webhook")
public class WebhookTriggerInboundController {

    private final WebhookTriggerApi webhookTriggerApi;

    public WebhookTriggerInboundController(WebhookTriggerApi webhookTriggerApi) {
        this.webhookTriggerApi = webhookTriggerApi;
    }

    @AuditAction(action = "webhook-trigger.fire", description = "Webhook 触发器触发", targetType = "webhook-trigger")
    @PostMapping("/{token}")
    public WebhookTriggerApi.WebhookTriggerRunResult trigger(@PathVariable String token,
            @RequestBody(required = false) Map<String, Object> payload) {
        return webhookTriggerApi.trigger(token, payload);
    }
}
