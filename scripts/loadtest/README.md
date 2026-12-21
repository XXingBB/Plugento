# 压测脚本（k6）

## 运行

```bash
k6 run scripts/loadtest/k6-chat-flow.js \
  -e BASE_URL=http://localhost:8080 \
  -e LOADTEST_USERNAME='<username>' \
  -e LOADTEST_PASSWORD='<password>' \
  -e VUS=10 -e DURATION=30s
```

- 脚本流程：登录 → 创建会话 → 发送一条 Run → 记录 `run_start_duration`、`chat_flow_fail_rate`、`checks`。
- 仅供隔离环境使用；不要对生产库直接跑高并发。`LOADTEST_USERNAME` 与 `LOADTEST_PASSWORD` 必须由环境提供（缺失会报错），不写入仓库。
- 默认阈值是 smoke 基线（p95 run_start < 2000ms，失败率 < 1%），不是正式 SLO 承诺；见 `slo-baseline.md` 与 `.agent/topics/agent-run-tracing.md` §6 的后续拍板计划。

## 分级场景（待压测前单独拍板）

| 场景 | 并发 | 时长 | 目标 |
| --- | --- | --- | --- |
| smoke | 1–10 VU | 30s | 链路可用、指标可采 |
| ramp | 50 → 200 → 500 → 1000 | 阶梯 | 找拐点；p95/p99、队列滞后、丢弃数 |
| soak | 50 VU | 30–60min | 内存/GC/连接池稳定 |
