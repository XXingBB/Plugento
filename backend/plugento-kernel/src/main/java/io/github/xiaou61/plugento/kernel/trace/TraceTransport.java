package io.github.xiaou61.plugento.kernel.trace;

import java.util.List;

/** Trace 异步队列传输：生产使用 Redis Streams，测试/无 Redis 时使用有界内存队列。 */
public interface TraceTransport extends AutoCloseable {

    record QueuedMessage(String id, String payload) {}

    boolean publish(String envelopeJson);

    List<QueuedMessage> poll(int max, long timeoutMs);

    void ack(List<QueuedMessage> messages);

    /** 接管超时未确认的 pending 消息并返回给 Worker 重放（默认实现无 pending 概念）。 */
    default List<QueuedMessage> reclaimPending() {
        return List.of();
    }

    @Override
    default void close() {}
}
