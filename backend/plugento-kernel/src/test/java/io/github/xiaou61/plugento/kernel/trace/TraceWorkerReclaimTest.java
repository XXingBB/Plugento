package io.github.xiaou61.plugento.kernel.trace;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.atLeastOnce;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class TraceWorkerReclaimTest {

    @Test
    @DisplayName("TraceWorker 每轮周期 XAUTOCLAIM 并把接管的 pending 消息写库")
    void reclaimsPendingOnIntervalAndWritesClaimedMessages() throws Exception {
        TraceProperties properties = new TraceProperties();
        properties.setEnabled(true);
        properties.setPendingReclaimIntervalMs(1_000);
        properties.setBatchSize(10);
        properties.setPollTimeoutMs(20);
        TraceJdbc traceJdbc = mock(TraceJdbc.class);
        when(traceJdbc.available()).thenReturn(true);
        TraceStoreWriter writer = mock(TraceStoreWriter.class);

        AtomicInteger reclaims = new AtomicInteger();
        TraceTransport transport = new TraceTransport() {
            @Override
            public boolean publish(String envelopeJson) {
                return true;
            }

            @Override
            public List<QueuedMessage> poll(int max, long timeoutMs) {
                try {
                    Thread.sleep(20);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return List.of();
            }

            @Override
            public void ack(List<QueuedMessage> messages) {}

            @Override
            public List<QueuedMessage> reclaimPending() {
                return reclaims.getAndIncrement() == 0
                        ? List.of(new QueuedMessage("1-0", "{\"kind\":\"span\"}")) : List.of();
            }
        };

        TraceWorker worker = new TraceWorker(transport, writer, traceJdbc, properties);
        worker.run(null);
        try {
            long deadline = System.currentTimeMillis() + 3_000;
            while (reclaims.get() < 2 && System.currentTimeMillis() < deadline) {
                Thread.sleep(50);
            }
            assertThat(reclaims.get()).isGreaterThanOrEqualTo(2);
            verify(writer, atLeastOnce()).writeBatch(org.mockito.ArgumentMatchers.argThat(
                    payloads -> payloads != null && payloads.contains("{\"kind\":\"span\"}")));
        } finally {
            worker.stop();
        }
    }
}
