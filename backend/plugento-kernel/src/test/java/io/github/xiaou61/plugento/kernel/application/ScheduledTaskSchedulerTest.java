package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import io.github.xiaou61.plugento.kernel.api.chat.ChatApi;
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
}
