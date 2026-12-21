package io.github.xiaou61.plugento.kernel.event;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.xiaou61.plugento.kernel.api.chat.RunSubscription;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.Test;

class RunEventHubTest {

    @Test
    void replayAndLivePublishAreSerializedInSeqOrder() throws Exception {
        RunEventHub hub = new RunEventHub();
        hub.publish(7L, "run.started", Map.of());
        hub.publish(7L, "message.delta", Map.of("text", "a"));

        List<Long> delivered = Collections.synchronizedList(new ArrayList<>());
        AtomicInteger active = new AtomicInteger();
        AtomicBoolean overlapped = new AtomicBoolean();
        CountDownLatch firstEntered = new CountDownLatch(1);
        CountDownLatch releaseFirst = new CountDownLatch(1);

        Thread consumer = new Thread(() -> {
            RunSubscription subscription = hub.subscribe(7L, 0L, event -> {
                if (active.incrementAndGet() > 1) {
                    overlapped.set(true);
                }
                delivered.add(event.seq());
                if (event.seq() == 1L) {
                    firstEntered.countDown();
                    try {
                        releaseFirst.await(2, TimeUnit.SECONDS);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                }
                active.decrementAndGet();
            });
            subscription.close();
        });
        consumer.start();
        assertThat(firstEntered.await(2, TimeUnit.SECONDS)).isTrue();

        // 回放 seq=1 被阻塞期间并发发布实时事件（含 run.finished）
        hub.publish(7L, "run.finished", Map.of("runId", 7L));
        releaseFirst.countDown();
        consumer.join(2000);

        assertThat(overlapped).isFalse();
        assertThat(delivered).containsExactly(1L, 2L, 3L);
    }

    @Test
    void replayOfFinishedRunDeliversHistoryOnceAndHonorsAfterSeq() {
        RunEventHub hub = new RunEventHub();
        hub.publish(9L, "run.started", Map.of());
        hub.publish(9L, "message.done", Map.of("text", "ok"));
        hub.publish(9L, "run.finished", Map.of("runId", 9L));

        List<String> all = new ArrayList<>();
        hub.subscribe(9L, 0L, event -> all.add(event.type() + "#" + event.seq())).close();
        assertThat(all).containsExactly("run.started#1", "message.done#2", "run.finished#3");

        List<Long> after = new ArrayList<>();
        hub.subscribe(9L, 2L, event -> after.add(event.seq())).close();
        assertThat(after).containsExactly(3L);
    }
}
