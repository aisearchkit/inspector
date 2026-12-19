# 持续诊断与告警投递（1.4.0）

## 调度模型

**定时诊断按集群启用，默认关闭。** 新建或升级后的集群不会自动执行定时诊断；启用它不会改变独立运行的 10 秒性能采样器。

- 通过 `GET/PUT /api/clusters/{id}/diagnostics/schedule` 配置。
- 周期范围：60 秒至 24 小时。界面提供 1 分钟、5 分钟、15 分钟、30 分钟和 1 小时预设；API 接受范围内任意整数秒。
- 新建计划默认显示 5 分钟。
- 调度器每 5 秒扫描一次到期任务；每个集群最多一个运行中的诊断任务。启动 Worker 前先获取全局信号量，不会积累无界的等待 Goroutine。
- 默认值：全局并发 2 个集群、单次超时 90 秒、最多 ±30 秒随机抖动（不会超过该集群周期的 25%）、连续 2 次完整观测后触发、最大退避 30 分钟。
- 全局安全参数：
  - `INSPECTOR_DIAGNOSTIC_TIMEOUT`（5 秒至 5 分钟）
  - `INSPECTOR_DIAGNOSTIC_MAX_CONCURRENT`（1–8）
  - `INSPECTOR_DIAGNOSTIC_JITTER`（0–10 分钟）
  - `INSPECTOR_DIAGNOSTIC_MAX_BACKOFF`（至少为默认 5 分钟周期，最多 24 小时）
  - `INSPECTOR_DIAGNOSTIC_PENDING_OBSERVATIONS`（1–5）
- 失败任务使用指数退避；上限取全局最大退避和该集群诊断周期中的较大值。成功运行后重置失败计数。
- 删除集群时会立即调用调度器取消钩子；调度器仍每 5 秒核对集群列表作为兜底。程序退出时取消根 Context，并等待诊断 Worker 结束后再关闭存储。
- 当前没有独立的节点级定时 Worker。节点范围的 Finding 使用证据实体作为去重键；后续完整的集群诊断若不再发现该节点问题，可将其告警恢复。

完整诊断引擎仍负责一次诊断内部的请求；调度器不会从 10 秒性能采样循环中触发诊断。

## 告警生命周期与数据质量

持久化状态机：

`Pending → Firing → Resolved`

- 去重键：集群 + 规则代码 + 证据实体 ID（没有实体时回退到 Finding ID）。
- 新 Finding 进入 Pending。默认需要连续 2 次**完整观测**才进入 Firing。
- 部分、失败、缺失或过期证据不会推进 Pending，也不能据此恢复已有告警。仅缺少可选的 allocation explain 补充说明不会阻断基于集群健康、索引和分片基础数据的告警转换。部分诊断中仍然存在的 Finding 可以更新摘要；但在部分数据中没有发现某 Finding，不代表问题已经恢复。
- 完整诊断中 Pending 告警消失时直接结束，不发送恢复通知；Firing 告警消失时记录恢复事件并发送恢复通知。
- 已恢复的问题再次出现时，重新进入 Pending，并开始新的观测窗口。
- 告警状态、状态变更和通知 Outbox 在 SQLite 事务中写入。每个集群最多保留最近 5,000 条已恢复告警、2,000 条告警事件和 2,000 条通知投递记录；Pending/Firing 告警不会被历史清理删除。删除集群时，计划、告警、事件和投递记录通过外键级联清理。
- Webhook 事件包含严重级别、标题、受影响实体、观测窗口（首次/最近观测）、数据质量状态和建议验证动作。它是排查线索，不是根因结论。

## Webhook 安全与投递

在“全局设置 → 网络 → 诊断告警 Webhook”中配置。

- 保存 URL 前，必须在服务端设置 `INSPECTOR_WEBHOOK_ENCRYPTION_KEY`。URL 使用 AES-256-GCM 加密，密钥由环境变量经 SHA-256 派生。设置 API 永远不会返回 URL。重启、备份和恢复期间必须保持密钥一致；丢失或更换密钥后，原 URL 将无法解密，需要清除并重新配置。
- 只允许 443 端口的 HTTPS DNS 主机名。拒绝 IP 字面量、userinfo 和 URL fragment。DNS 的所有解析结果都必须是公网地址；回环、私有、链路本地、组播、运营商级 NAT 和保留/文档地址段均会被拦截。
- 每次投递都会重新解析 DNS，并将已验证 IP 固定到 Dialer，降低 DNS Rebinding 风险；不使用环境代理，也不跟随 HTTP 重定向。TLS 主机名校验保持开启，最低 TLS 1.2。
- 请求超时 8 秒；响应体最多读取 4 KiB。投递历史只保存经过清理的错误文本/状态码，不保存 URL 或响应体。
- 通知异步投递。Worker 每 3 秒扫描一次，每次串行发送一条，最多尝试 5 次，指数退避间隔为 30、60、120、240 秒。进程异常退出留下的 `sending` 记录在 2 分钟租约到期后重新进入投递队列。最终状态为 `sent` 或 `failed`，中间状态包括 `queued`、`sending` 和 `retry`。投递语义为至少一次：每个事件包含稳定的 `event_id` 和 `Idempotency-Key` 请求头，接收端可据此去重处理进程异常退出前已成功但尚未写回状态的重复投递。
- “发送测试通知”会直接发送一次测试消息并返回结果，不会创建告警状态变更记录。

## API

- `GET /api/clusters/{id}/diagnostics/schedule`
- `PUT /api/clusters/{id}/diagnostics/schedule` — `{ "enabled": true, "interval_seconds": 300 }`
- `GET /api/clusters/{id}/alerts?state=pending|firing|resolved`
- `GET /api/clusters/{id}/alerts/events`
- `GET /api/clusters/{id}/alerts/notifications`
- `GET /api/notifications/webhook` — 只返回是否已配置
- `PUT /api/notifications/webhook` — `{ "url": "https://..." }`；URL 为空时清除配置
- `POST /api/notifications/webhook/test`

## 验证范围与限制

单元、SQLite、API、race 和 Playwright 测试覆盖计划启用/校验、并发限制、取消、状态转换、部分证据保护、Outbox 持久化、重试、加密、DNS/SSRF 拦截和界面流程。尚未对真实第三方 Webhook 端点完成在线认证。建议先评估目标集群诊断请求负载，再逐个启用计划。Web UI 仍没有内置用户认证，只能放在可信的认证 TLS 边界之后。
