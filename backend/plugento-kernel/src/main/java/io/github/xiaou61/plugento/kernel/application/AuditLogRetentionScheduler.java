package io.github.xiaou61.plugento.kernel.application;

import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.stereotype.Component;

/** 审计日志保留清理调度：`plugento.audit-log.retention-days` > 0 时按间隔删除过期 audit_logs。 */
@Component
public class AuditLogRetentionScheduler implements ApplicationRunner {

    private static final Logger log = LoggerFactory.getLogger(AuditLogRetentionScheduler.class);

    private final AuditLogRetentionService service;
    private volatile boolean running = true;
    private Thread schedulerThread;

    public AuditLogRetentionScheduler(AuditLogRetentionService service) {
        this.service = service;
    }

    @Override
    public void run(ApplicationArguments args) {
        if (!service.enabled()) {
            return;
        }
        schedulerThread = Thread.ofVirtual().name("plugento-audit-log-retention").start(() -> {
            long intervalMillis = service.cleanupIntervalMinutes() * 60_000L;
            while (running) {
                try {
                    Thread.sleep(intervalMillis);
                    int deleted = service.cleanup();
                    if (deleted > 0) {
                        log.info("审计日志保留清理完成：删除 {} 条", deleted);
                    }
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                    break;
                } catch (RuntimeException e) {
                    log.warn("审计日志保留清理失败：{}", e.getMessage());
                }
            }
        });
    }

    @PreDestroy
    public void stop() {
        running = false;
        if (schedulerThread != null) {
            schedulerThread.interrupt();
        }
    }
}
