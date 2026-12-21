package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.kernel.api.chat.ChatApi;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskMapper;
import io.github.xiaou61.plugento.kernel.persistence.ScheduledTaskRow;
import jakarta.annotation.PreDestroy;
import java.time.Instant;
import java.util.List;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.stereotype.Component;

/** 定时触发器调度器：轮询 enabled 的 scheduled_tasks，到期用创建者身份向绑定会话发起 Run。 */
@Component
public class ScheduledTaskScheduler implements ApplicationRunner {

    private static final Logger log = LoggerFactory.getLogger(ScheduledTaskScheduler.class);

    private final ScheduledTaskMapper taskMapper;
    private final ChatApi chatApi;
    private final long pollIntervalMs;
    private final ScheduledExecutorService executor = Executors.newSingleThreadScheduledExecutor(runnable -> {
        Thread thread = new Thread(runnable, "plugento-scheduled-tasks");
        thread.setDaemon(true);
        return thread;
    });

    public ScheduledTaskScheduler(ScheduledTaskMapper taskMapper, ChatApi chatApi,
            @Value("${plugento.scheduled-tasks.poll-interval-ms:15000}") long pollIntervalMs) {
        this.taskMapper = taskMapper;
        this.chatApi = chatApi;
        this.pollIntervalMs = pollIntervalMs;
    }

    @Override
    public void run(ApplicationArguments args) {
        if (pollIntervalMs <= 0) {
            return;
        }
        executor.scheduleWithFixedDelay(this::tick, pollIntervalMs, pollIntervalMs, TimeUnit.MILLISECONDS);
    }

    private void tick() {
        try {
            runDue(Instant.now());
        } catch (RuntimeException e) {
            log.warn("定时触发器轮询失败：{}", e.getMessage());
        }
    }

    /** 执行所有已到期任务，返回本次触发的数量（测试可直接调用）。 */
    public int runDue(Instant now) {
        int fired = 0;
        for (ScheduledTaskRow task : taskMapper.listEnabled()) {
            if (task.enabled == null || !task.enabled) {
                continue;
            }
            Instant next = ScheduledTaskService.nextRunAt(task);
            if (next == null || next.isAfter(now)) {
                continue;
            }
            if (taskMapper.claimRun(task.id, task.lastRunAt, now, now) == 0) {
                continue; // 另一个副本已先 claim
            }
            try {
                chatApi.startRun(task.workspaceId, task.createdBy, task.sessionId, task.prompt, List.of(), null);
                fired++;
            } catch (RuntimeException e) {
                String message = e.getMessage() == null ? e.getClass().getSimpleName() : e.getMessage();
                taskMapper.setLastError(task.id, message.length() > 1000 ? message.substring(0, 1000) : message, now);
                log.warn("定时任务 {} 触发失败：{}", task.id, message);
            }
        }
        return fired;
    }

    @PreDestroy
    public void stop() {
        executor.shutdownNow();
    }
}
