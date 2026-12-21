package io.github.xiaou61.plugento.kernel.application;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.xiaou61.plugento.kernel.api.core.ChatMessage;
import java.util.ArrayList;
import java.util.List;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class ContextWindowTrimmerTest {

    @Test
    @DisplayName("超出上下文窗口时从最旧消息开始丢弃，保留最近消息")
    void trimsOldestMessages() {
        List<ChatMessage> messages = List.of(
                new ChatMessage("user", "a".repeat(800)),
                new ChatMessage("assistant", "b".repeat(800)),
                new ChatMessage("user", "c".repeat(800)));
        List<ChatMessage> out = ContextWindowTrimmer.trim(messages, 3000);
        assertThat(out).hasSize(2);
        assertThat(out.get(0).content()).startsWith("b");
        assertThat(out.get(out.size() - 1).content()).startsWith("c");
    }

    @Test
    @DisplayName("最新一条自身就超过预算时截断保留其尾部")
    void truncatesOversizedNewestMessage() {
        ChatMessage newest = new ChatMessage("user", "x".repeat(5000));
        List<ChatMessage> out = ContextWindowTrimmer.trim(new ArrayList<>(List.of(newest)), 1200);
        assertThat(out).hasSize(1);
        assertThat(out.get(0).content().length()).isLessThan(5000);
        assertThat(out.get(0).content()).endsWith("x");
    }

    @Test
    @DisplayName("未超预算时原样返回")
    void keepsAllWhenUnderBudget() {
        List<ChatMessage> messages = List.of(new ChatMessage("user", "hello"));
        assertThat(ContextWindowTrimmer.trim(messages, 128000)).isEqualTo(messages);
    }
}
