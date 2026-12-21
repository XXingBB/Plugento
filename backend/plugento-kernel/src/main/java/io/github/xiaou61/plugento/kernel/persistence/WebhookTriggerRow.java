package io.github.xiaou61.plugento.kernel.persistence;

import java.time.Instant;

public class WebhookTriggerRow {
    public Long id;
    public Long workspaceId;
    public String name;
    public String tokenHash;
    public String tokenPrefix;
    public Long sessionId;
    public String prompt;
    public Boolean enabled;
    public Long createdBy;
    public Instant lastTriggeredAt;
    public String lastError;
    public Instant createdAt;
    public Instant updatedAt;
}
