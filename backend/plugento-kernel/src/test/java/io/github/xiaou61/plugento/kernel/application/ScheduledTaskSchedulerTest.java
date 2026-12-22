package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import io.github.xiaou61.plugento.kernel.api.chat.ChatApi;
import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.chat.RunView;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskMapper;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskRow;
import java.time.Instant;
import java.util.List;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class ScheduledTaskSchedulerTest {

    @Test
    @DisplayName("到期的定时触发器会用创建者身份启动会话 Run 并记录 lastRunAt")
    void runDueFiresDueTask() {
        ScheduledTaskMapper mapper = mock(ScheduledTaskMapper.class);
        ChatApi chatApi = mock(ChatApi.class);
        Instant now = Instant.parse("2026-12-21T10:05:00Z");
        ScheduledTaskRow task = new ScheduledTaskRow();
        task.id = 1L;
        task.workspaceId = 7L;
        task.sessionId = 8L;
        task.createdBy = 9L;
        task.name = "每分钟触发";
        task.cronExpression = "0 * * * * *";
        task.prompt = "请检查";
        task.enabled = true;
        task.createdAt = now.minusSeconds(300);
        when(mapper.listEnabled()).thenReturn(List.of(task));
        when(mapper.claimRun(1L, null, now, now)).thenReturn(1);

        ScheduledTaskScheduler scheduler = new ScheduledTaskScheduler(mapper, chatApi, 0L);

        assertThat(scheduler.runDue(now)).isEqualTo(1);
        verify(chatApi).startRun(7L, 9L, 8L, "请检查", List.of(), null);
        verify(mapper).claimRun(1L, null, now, now);

        when(mapper.claimRun(1L, null, now, now)).thenReturn(0);
        assertThat(scheduler.runDue(now)).isZero();
    }

    @Test
    @DisplayName("未到期的定时触发器不会触发")
    void runDueSkipsNotYetDueTask() {
        ScheduledTaskMapper mapper = mock(ScheduledTaskMapper.class);
        ChatApi chatApi = mock(ChatApi.class);
        Instant now = Instant.parse("2026-12-21T09:00:00Z");
        ScheduledTaskRow task = new ScheduledTaskRow();
        task.id = 1L;
        task.workspaceId = 7L;
        task.sessionId = 8L;
        task.createdBy = 9L;
        task.cronExpression = "0 9 * * * *";
        task.prompt = "请检查";
        task.enabled = true;
        task.createdAt = now.minusSeconds(60);
        when(mapper.listEnabled()).thenReturn(List.of(task));

        ScheduledTaskScheduler scheduler = new ScheduledTaskScheduler(mapper, chatApi, 0L);

        assertThat(scheduler.runDue(now)).isZero();
        verify(chatApi, never()).startRun(7L, 9L, 8L, "请检查", List.of(), null);
    }

    @Test
    @DisplayName("同步返回终态 FAILED 时把 errorMessage 写回 last_error")
    void runDueRecordsTerminalFailure() {
        ScheduledTaskMapper mapper = mock(ScheduledTaskMapper.class);
        ChatApi chatApi = mock(ChatApi.class);
        Instant now = Instant.parse("2026-12-21T10:05:00Z");
        ScheduledTaskRow task = dueTask(now);
        when(mapper.listEnabled()).thenReturn(List.of(task));
        when(mapper.claimRun(1L, null, now, now)).thenReturn(1);
        when(chatApi.startRun(7L, 9L, 8L, "请检查", List.of(), null))
                .thenReturn(new RunView(11L, 8L, "FAILED", null, null, "E1", "失败原因", now.minusSeconds(1), now));

        assertThat(new ScheduledTaskScheduler(mapper, chatApi, 0L).runDue(now)).isEqualTo(1);
        verify(mapper).setResult(1L, now, "失败原因", now);
    }

    @Test
    @DisplayName("会话已不存在时停用任务，避免永久重试")
    void runDueDisablesTaskWhenSessionMissing() {
        ScheduledTaskMapper mapper = mock(ScheduledTaskMapper.class);
        ChatApi chatApi = mock(ChatApi.class);
        Instant now = Instant.parse("2026-12-21T10:05:00Z");
        ScheduledTaskRow task = dueTask(now);
        when(mapper.listEnabled()).thenReturn(List.of(task));
        when(mapper.claimRun(1L, null, now, now)).thenReturn(1);
        when(chatApi.startRun(7L, 9L, 8L, "请检查", List.of(), null))
                .thenThrow(new NotFoundException("会话不存在"));

        assertThat(new ScheduledTaskScheduler(mapper, chatApi, 0L).runDue(now)).isZero();
        verify(mapper).disable(1L, "会话不存在", now);
    }

    private static ScheduledTaskRow dueTask(Instant now) {
        ScheduledTaskRow task = new ScheduledTaskRow();
        task.id = 1L;
        task.workspaceId = 7L;
        task.sessionId = 8L;
        task.createdBy = 9L;
        task.name = "每分钟触发";
        task.cronExpression = "0 * * * * *";
        task.prompt = "请检查";
        task.enabled = true;
        task.createdAt = now.minusSeconds(300);
        return task;
    }
}
