package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.kernel.persistence.AuditLogMapper;
import java.time.Duration;
import java.time.Instant;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

/** 审计日志保留清理：`plugento.audit-log.retention-days`（默认 0=不清理）之前记录定时删除。 */
@Service
public class AuditLogRetentionService {

    private final AuditLogMapper mapper;
    private final int retentionDays;
    private final int cleanupIntervalMinutes;

    public AuditLogRetentionService(AuditLogMapper mapper,
            @Value("${plugento.audit-log.retention-days:0}") int retentionDays,
            @Value("${plugento.audit-log.cleanup-interval-minutes:60}") int cleanupIntervalMinutes) {
        this.mapper = mapper;
        this.retentionDays = retentionDays;
        this.cleanupIntervalMinutes = cleanupIntervalMinutes;
    }

    public boolean enabled() {
        return retentionDays > 0;
    }

    public int cleanup() {
        return cleanup(Instant.now());
    }

    public int cleanup(Instant now) {
        if (retentionDays <= 0) {
            return 0;
        }
        return mapper.deleteOlderThan(now.minus(Duration.ofDays(retentionDays)));
    }

    public int cleanupIntervalMinutes() {
        return Math.max(1, cleanupIntervalMinutes);
    }
}
