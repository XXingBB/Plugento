package io.github.xiaou61.plugento.kernel.api.admin;

import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import java.time.Instant;

/** 管理端定时触发器：按 cron 周期自动向会话发起 Run。 */
public interface ScheduledTaskApi {

    record ScheduledTaskView(
            long id,
            long sessionId,
            String name,
            String cronExpression,
            String prompt,
            boolean enabled,
            long createdBy,
            Instant lastRunAt,
            String lastError,
            Instant nextRunAt,
            Instant createdAt,
            Instant updatedAt) {}

    record ScheduledTaskInput(String name, Long sessionId, String cronExpression, String prompt, Boolean enabled) {}

    PageResult<ScheduledTaskView> list(long workspaceId, PageQuery query);

    ScheduledTaskView create(long workspaceId, long userId, ScheduledTaskInput input);

    ScheduledTaskView update(long workspaceId, long id, ScheduledTaskInput input);

    void delete(long workspaceId, long id);
}
