package io.github.xiaou61.plugento.kernel.api.chat;

/** 请求被限流（HTTP 429）。 */
public class RateLimitException extends RuntimeException {

    public RateLimitException(String message) {
        super(message);
    }
}
