# 故障诊断

先看 gateway_status，绑定相同站点、客户端和精确模型的恢复点。WorkBuddy 多模型必须核对对应 entry_matches。携带同一 backup_id 执行 gateway_diagnose。无法确定时请用户按密钥名称和分组选择。不要从 .zshrc、环境变量或其他客户端找替代凭据。仅远程 MCP 可用时，用 diagnose 核对指定密钥和模型的服务端状态，说明无法验证本机文件。

接入后分别读 changed、file_verified 或 entry_verified、post_check.state、test_state 和 runtime_verified。check_failed 说明只读检查未通过，尚未实测。unconfirmed 表示无法确认执行结果，不重试。skipped 表示测试未发起，按 test.error 解释原因。unchanged 表示连接未变。probe_succeeded 只能证明这次网关响应成功。probe_inconclusive、网络中断或超时可能已扣费，先核对历史，禁止自动重放。用户明确要求另测一次才使用 gateway_probe。

近 15 分钟最多 10 条历史按账号、Key、模型匹配，不能单凭时间认定具体客户端。上游 502 只报告阶段与次数，不能推断 DNS 或握手原因。无记录、无权限和监控不可用都不等于零消费。

单独的助手对话 chat 需要 paid_chat。直连实测 gateway_probe 需要已核实的本地恢复点和 API 密钥管理授权，不能用 chat 替代。CC Switch 发出的导入请求不能当作直连恢复点。
