# 压测基线与 SLO（v0 草稿，待正式拍板）

状态：v0 只有 smoke 默认阈值，正式数值按 `.agent/topics/agent-run-tracing.md` §6 的流程在压测前单独拍板。

## 采集指标

| 指标 | k6 名/来源 |
| --- | --- |
| Run 启动延迟 | `run_start_duration` |
| 流程失败率 | `chat_flow_fail_rate`、`checks` |
| 端到端 p50/p95/p99 | `http_req_duration` |
| 队列滞后/丢弃数 | Trace Worker 指标（管理端 Trace） |
| 错误率 | `http_req_failed` |

## 候选验收口径（来自 §6.3）

- 追踪写入额外延迟 p99 < 5ms/步，或 < 1~2% 端到端耗时。
- 压测中 Run 状态/汇总零丢失、零错乱；队列积压可恢复。
- 过载降级：状态/错误/人工确认/汇总必须保留，仅采样丢弃普通健康 trace 明细并报警。
- trace 写入不打满业务连接池，不拖慢登录/会话接口。
- 重启/多实例下 SSE 按 `seq` 断线续传，不重不漏。

## 默认 smoke 阈值

`k6-chat-flow.js` 的 `thresholds`：`checks > 0.99`、`chat_flow_fail_rate < 0.01`、`run_start_duration p(95) < 2000ms`。
