package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import io.github.xiaou61.plugento.kernel.persistence.AuditLogMapper;
import java.time.Instant;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

class AuditLogRetentionServiceTest {

    @Test
    @DisplayName("retention-days>0 时按 cutoff 删除过期 audit_logs")
    void cleansUpOldAuditLogs() {
        AuditLogMapper mapper = mock(AuditLogMapper.class);
        when(mapper.deleteOlderThan(any())).thenReturn(3);
        AuditLogRetentionService service = new AuditLogRetentionService(mapper, 30, 60);
        Instant now = Instant.parse("2026-12-21T10:00:00Z");

        assertThat(service.cleanup(now)).isEqualTo(3);
        ArgumentCaptor<Instant> cutoff = ArgumentCaptor.forClass(Instant.class);
        verify(mapper).deleteOlderThan(cutoff.capture());
        assertThat(cutoff.getValue()).isEqualTo(now.minusSeconds(30L * 24 * 3600));
    }

    @Test
    @DisplayName("retention-days=0 时关闭清理，不调用 mapper")
    void disabledByDefault() {
        AuditLogMapper mapper = mock(AuditLogMapper.class);
        AuditLogRetentionService service = new AuditLogRetentionService(mapper, 0, 60);

        assertThat(service.enabled()).isFalse();
        assertThat(service.cleanup(Instant.now())).isZero();
        verify(mapper, never()).deleteOlderThan(any());
    }
}
