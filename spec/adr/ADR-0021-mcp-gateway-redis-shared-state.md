# ADR-0021 · MCP 网关多实例共享状态采用可选 Redis 模式

- 状态：Accepted
- 日期：2026-12-21
- 相关：[extensions/mcp-gateway-plugin-spec.md](../extensions/mcp-gateway-plugin-spec.md)、[architecture/overview.md](../architecture/overview.md)、[operations/security-and-config.md](../operations/security-and-config.md)、[ADR-0020](ADR-0020-mcp-gateway-plugin-contract.md)

## 背景

MCP 网关（`mcp-gateway/`）首版为单实例形态：Server 配置、workspace 凭据、OAuth 配置与调用日志存本地 SQLite；实时事件 Hub、限流计数、熔断状态、OAuth 令牌缓存与活跃调用数都在进程内。部署多个实例（负载均衡/滚动发布/水平扩容）时，配置写入只落在一个实例、SSE 流转图只能看到本实例调用、限流与熔断计数各算各的、OAuth 令牌重复换取，行为不一致。

需要选定一种外部存储方案承载多实例共享状态。用户在「Redis 共享状态」与「MySQL 共享库」之间拍板选择 **Redis**。

## 决策

1. **Redis 作为可选共享状态层**：新增 `PLUGENTO_MCP_GATEWAY_REDIS_URL`（`redis://` / `rediss://`）。非空时网关切换为 Redis 共享模式；留空保持单实例本地 SQLite + 进程内状态，不破坏现有部署与测试。
2. **存储抽象**：`internal/store/backend.go` 定义 `store.Backend`，`*store.Store`（SQLite）与 `*store.RedisStore`（Redis）都实现它；`gateway.New` 通过类型断言识别 Redis 模式并启动 Pub/Sub 循环。
3. **Redis 数据布局**（前缀 `PLUGENTO_MCP_GATEWAY_REDIS_PREFIX`，默认 `mgw:`）：
   - Server 配置：`servers:byref`（Hash ref→id）、`servers:next`（自增 ID）、`server:<id>`（JSON，含两个 `enc:v1:` 密文字段）；工具清单/错误刷新用 WATCH 乐观锁读改写，避免多实例健康探测互相覆盖。
   - workspace 凭据：`wscreds:<serverID>`（Hash workspaceId→密文 JSON）。
   - OAuth 配置：`oauth:<serverID>`（JSON，`clientSecret` 密文）。
   - 调用日志：`calls`（ZSET，score=时间戳）+ `call:<id>`（JSON）；带过滤条件的分页按时间倒序扫描全部日志（日志量大后需改索引）。
4. **实时事件**：`events` Pub/Sub 频道；事件信封带发布实例 `origin`，订阅端去重后注入本地 Hub，因此各实例的 `/admin/api/stream` 都能收到任意实例触发的 `call.started/completed/failed`。本地 80 条回放缓冲保留。
5. **缓存失效**：管理端修改/删除 Server、workspace 凭据或 OAuth 配置后，发 `control` 频道 `server.invalidate` 消息；所有实例丢弃该 Server 的缓存客户端（HTTP 客户端/Cookie 头/stdio 进程句柄），OAuth 变更同时清理令牌缓存（Redis 中按前缀 SCAN 删除 + 本实例内存）。
6. **共享治理状态**：
   - 限流：Lua `INCR + PEXPIRE` 固定分钟窗口，key `rate:<serverID>:<unixMinute>`。
   - 熔断：Lua 读取 Redis `TIME`，维护 Hash `circuit:<serverID>`（`failures/openUntil/lastError`）；打开、冷却后半开重置、成功清零均为原子操作，避免多实例时钟/竞态分歧。
   - `activeCalls`：ZSET `active` 记录进行中的 callId（score=开始毫秒），读取 `overview` 时惰性清理超过请求超时上限的残留（实例崩溃遗留）。
   - OAuth 令牌缓存：`oauth_token:<cacheKey>`，TTL = `expires_in - 15s`。
7. **故障策略**：Redis 不可用时，限流/熔断查询按放行处理并记录日志（保证工具调用可用性优先）；配置与日志读写返回错误，**不**静默降级到本地 SQLite（避免脑裂）。
8. **保持实例本地的部分**：stdio 子进程（每个实例各自拉起并托管）、产物目录与产物上传回调、SSE 回放缓冲、本地客户端缓存（靠 `control` 频道失效）。

## 后果

- 正面：多实例共享配置、凭据、OAuth 配置与调用日志；任意实例触发的事件都能出现在管理端流转图；限流/熔断/OAuth 令牌缓存/活跃调用数跨实例一致；未配置 Redis 时行为与之前完全一致。
- 代价：新增 go-redis 依赖与 Redis 运维要求（认证、内网隔离、持久化策略）；Redis 中的凭据仍依赖 `PLUGENTO_MCP_GATEWAY_SECRET_KEY` 解密，密钥需在所有实例一致；集成测试需要 Redis（CI 增加 `redis:7` service，本地无 Redis 时跳过）。
- 约束：Redis 故障时配置/日志不可写；带过滤条件的调用日志分页 O(N)；stdout/产物仍按实例本地处理；Redis 持久化关闭会丢失配置（生产 Redis 需开启 RDB/AOF 或外部持久化）。

## 备选方案与否决原因

- **MySQL 共享库**：需要新建库/账号与表结构或复用 Plugento MySQL；实时事件仍需另一套 Pub/Sub，限流/熔断需要轮询或额外原子操作，且用户已拍板 Redis，否决。
- **继续单实例 + 粘性会话**：不能水平扩容，实例故障时配置不可用，否决。
- **SQLite 放共享文件系统（NFS）**：WAL 在共享文件系统不可靠，Python/Go 跨主机锁不可靠，否决。
- **迁移到 etcd/Consul 等协调服务**：为小团队部署引入额外组件，能力与 Redis 重叠，否决。

## 参考

- 规范：[extensions/mcp-gateway-plugin-spec.md](../extensions/mcp-gateway-plugin-spec.md) 第 12 节「多实例共享状态（Redis）」
- 实现：`mcp-gateway/internal/store/backend.go`、`mcp-gateway/internal/store/redis.go`、`mcp-gateway/internal/gateway/gateway.go`、`mcp-gateway/internal/gateway/oauth.go`、`mcp-gateway/internal/gateway/data.go`
- 测试：`mcp-gateway/internal/gateway/redis_test.go`
- 部署说明：`mcp-gateway/README.md`、`spec/operations/security-and-config.md` §5.5
