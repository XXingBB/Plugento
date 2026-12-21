package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.common.util.AuditChanges;
import io.github.xiaou61.plugento.kernel.api.admin.ScheduledTaskApi;
import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskMapper;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskRow;
import io.github.xiaou61.plugento.kernel.persistence.SessionMapper;
import java.time.Instant;
import java.time.Duration;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.scheduling.support.CronExpression;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/** 定时触发器管理：scheduled_tasks CRUD + nextRunAt 计算；调度执行见 ScheduledTaskScheduler。 */
@Service
public class ScheduledTaskService implements ScheduledTaskApi {

    private final ScheduledTaskMapper taskMapper;
    private final SessionMapper sessionMapper;
    private final long pollIntervalMs;

    public ScheduledTaskService(ScheduledTaskMapper taskMapper, SessionMapper sessionMapper,
            @Value("${plugento.scheduled-tasks.poll-interval-ms:15000}") long pollIntervalMs) {
        this.taskMapper = taskMapper;
        this.sessionMapper = sessionMapper;
        this.pollIntervalMs = pollIntervalMs;
    }

    @Override
    public PageResult<ScheduledTaskView> list(long workspaceId, PageQuery query) {
        List<ScheduledTaskView> items = taskMapper.listByWorkspace(workspaceId).stream().map(this::toView).toList();
        return PageResult.slice(items, query);
    }

    @Override
    @Transactional
    public ScheduledTaskView create(long workspaceId, long userId, ScheduledTaskInput input) {
        if (input == null) {
            throw new IllegalArgumentException("请求体不能为空");
        }
        String name = requireText(input.name(), "name", 100);
        String prompt = requireText(input.prompt(), "prompt", 10000);
        String cron = requireCron(input.cronExpression());
        Long sessionId = input.sessionId();
        if (sessionId == null) {
            throw new IllegalArgumentException("sessionId 不能为空");
        }
        if (sessionMapper.findOwned(sessionId, workspaceId, userId).isEmpty()) {
            throw new NotFoundException("会话不存在：" + sessionId);
        }
        Instant now = Instant.now();
        ScheduledTaskRow row = new ScheduledTaskRow();
        row.workspaceId = workspaceId;
        row.sessionId = sessionId;
        row.name = name;
        row.cronExpression = cron;
        row.prompt = prompt;
        row.enabled = input.enabled() == null || input.enabled();
        row.createdBy = userId;
        row.createdAt = now;
        row.updatedAt = now;
        taskMapper.insert(row);
        Map<String, Object> after = new LinkedHashMap<>();
        after.put("id", row.id);
        after.put("name", row.name);
        after.put("cronExpression", row.cronExpression);
        AuditChanges.record(null, after);
        return toView(row);
    }

    @Override
    @Transactional
    public ScheduledTaskView update(long workspaceId, long id, ScheduledTaskInput input) {
        if (input == null) {
            throw new IllegalArgumentException("请求体不能为空");
        }
        ScheduledTaskRow row = taskMapper.find(id, workspaceId)
                .orElseThrow(() -> new NotFoundException("定时触发器不存在：" + id));
        Map<String, Object> before = snapshot(row);
        if (input.name() != null) {
            row.name = requireText(input.name(), "name", 100);
        }
        if (input.prompt() != null) {
            row.prompt = requireText(input.prompt(), "prompt", 10000);
        }
        if (input.cronExpression() != null) {
            row.cronExpression = requireCron(input.cronExpression());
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
        taskMapper.update(row);
        AuditChanges.record(before, snapshot(row));
        return toView(row);
    }

    @Override
    @Transactional
    public void delete(long workspaceId, long id) {
        ScheduledTaskRow row = taskMapper.find(id, workspaceId)
                .orElseThrow(() -> new NotFoundException("定时触发器不存在：" + id));
        Map<String, Object> before = snapshot(row);
        taskMapper.delete(id, workspaceId);
        AuditChanges.record(before, null);
    }

    private ScheduledTaskView toView(ScheduledTaskRow row) {
        return new ScheduledTaskView(
                row.id,
                row.sessionId,
                row.name,
                row.cronExpression,
                row.prompt,
                row.enabled == null || row.enabled,
                row.createdBy,
                row.lastRunAt,
                row.lastError,
                nextRunAt(row),
                row.createdAt,
                row.updatedAt);
    }

    static Instant nextRunAt(ScheduledTaskRow row) {
        if (row.cronExpression == null || row.cronExpression.isBlank()) {
            return null;
        }
        try {
            Instant baseline = row.lastRunAt != null ? row.lastRunAt : row.createdAt;
            ZonedDateTime next = CronExpression.parse(row.cronExpression)
                    .next(ZonedDateTime.ofInstant(baseline, ZoneOffset.UTC));
            return next == null ? null : next.toInstant();
        } catch (RuntimeException e) {
            return null;
        }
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

    private String requireCron(String expression) {
        if (expression == null || expression.isBlank()) {
            throw new IllegalArgumentException("cronExpression 不能为空");
        }
        String trimmed = expression.trim();
        try {
            CronExpression parsed = CronExpression.parse(trimmed);
            ZonedDateTime first = parsed.next(ZonedDateTime.now(ZoneOffset.UTC));
            if (first == null) {
                throw new IllegalArgumentException("cronExpression 没有未来执行时间");
            }
            if (pollIntervalMs > 0) {
                ZonedDateTime second = parsed.next(first);
                if (second != null && Duration.between(first, second).toMillis() < pollIntervalMs) {
                    throw new IllegalArgumentException("cronExpression 执行频率不能快于调度轮询间隔（" + pollIntervalMs + "ms）");
                }
            }
        } catch (IllegalArgumentException e) {
            throw new IllegalArgumentException("cronExpression 无效：" + e.getMessage());
        }
        return trimmed;
    }

    private static Map<String, Object> snapshot(ScheduledTaskRow row) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("name", row.name);
        out.put("sessionId", row.sessionId);
        out.put("cronExpression", row.cronExpression);
        out.put("prompt", row.prompt);
        out.put("enabled", row.enabled);
        return out;
    }
}
