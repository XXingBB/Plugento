package io.github.xiaou61.plugento.kernel.persistence;

import java.time.Instant;

public class ScheduledTaskRow {
    public Long id;
    public Long workspaceId;
    public Long sessionId;
    public String name;
    public String cronExpression;
    public String prompt;
    public Boolean enabled;
    public Long createdBy;
    public Instant lastRunAt;
    public String lastError;
    public Instant createdAt;
    public Instant updatedAt;
}
