package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.account.api.AuthenticatedUser;
import io.github.xiaou61.plugento.kernel.api.admin.WebhookTriggerApi;
import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/admin/webhook-triggers")
public class WebhookTriggerController {

    private final WebhookTriggerApi webhookTriggerApi;

    public WebhookTriggerController(WebhookTriggerApi webhookTriggerApi) {
        this.webhookTriggerApi = webhookTriggerApi;
    }

    @GetMapping
    public PageResult<WebhookTriggerApi.WebhookTriggerView> list(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @RequestParam(defaultValue = "1") int page,
            @RequestParam(defaultValue = "10") int size) {
        return webhookTriggerApi.list(user.workspaceId(), new PageQuery(page, size));
    }

    @AuditAction(action = "webhook-trigger.create", description = "新建 Webhook 触发器", targetType = "webhook-trigger")
    @PostMapping
    public WebhookTriggerApi.WebhookTriggerCreateResult create(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @RequestBody WebhookTriggerApi.WebhookTriggerInput input) {
        return webhookTriggerApi.create(user.workspaceId(), user.userId(), input);
    }

    @AuditAction(action = "webhook-trigger.update", description = "修改 Webhook 触发器", targetType = "webhook-trigger")
    @PatchMapping("/{id}")
    public WebhookTriggerApi.WebhookTriggerView update(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @PathVariable long id,
            @RequestBody WebhookTriggerApi.WebhookTriggerInput input) {
        return webhookTriggerApi.update(user.workspaceId(), id, input);
    }

    @AuditAction(action = "webhook-trigger.delete", description = "删除 Webhook 触发器", targetType = "webhook-trigger")
    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @PathVariable long id) {
        webhookTriggerApi.delete(user.workspaceId(), id);
        return ResponseEntity.noContent().build();
    }
}
