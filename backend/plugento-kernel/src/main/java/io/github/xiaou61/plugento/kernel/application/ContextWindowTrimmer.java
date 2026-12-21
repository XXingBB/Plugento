package io.github.xiaou61.plugento.kernel.application;

import io.github.xiaou61.plugento.kernel.api.core.ChatMessage;
import java.util.ArrayList;
import java.util.List;

/** 上下文窗口裁剪：按字符数近似 token（1 char = 1 token），保留最近的、能放进预算的消息。 */
public final class ContextWindowTrimmer {

    public static final int DEFAULT_CONTEXT_WINDOW = 128_000;
    private static final int RESERVED_OUTPUT_TOKENS = 1024;

    private ContextWindowTrimmer() {}

    public static List<ChatMessage> trim(List<ChatMessage> messages, Integer contextWindow) {
        if (messages == null || messages.isEmpty()) {
            return messages == null ? List.of() : messages;
        }
        int window = contextWindow == null || contextWindow <= 0 ? DEFAULT_CONTEXT_WINDOW : contextWindow;
        int budget = Math.max(1, window - RESERVED_OUTPUT_TOKENS);
        List<ChatMessage> out = new ArrayList<>();
        int used = 0;
        for (int i = messages.size() - 1; i >= 0; i--) {
            ChatMessage message = messages.get(i);
            String content = message.content() == null ? "" : message.content();
            int cost = Math.max(1, content.length());
            if (used + cost <= budget) {
                out.add(message);
                used += cost;
            } else if (out.isEmpty()) {
                // 最后一条（最新消息）超预算时截断以保留用户输入
                int room = Math.max(1, budget);
                out.add(new ChatMessage(message.role(), content.substring(Math.max(0, content.length() - room))));
                break;
            } else {
                break;
            }
        }
        java.util.Collections.reverse(out);
        return out;
    }
}
