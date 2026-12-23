# 故障诊断

先看 gateway_status，绑定相同站点、客户端和精确模型的恢复点。WorkBuddy 多模型必须核对对应 entry_matches。携带同一 backup_id 执行 gateway_diagnose。无法确定时请用户按密钥名称和分组选择。不要从 .zshrc、环境变量或其他客户端找替代凭据。仅远程 MCP 可用时，用 diagnose 核对指定密钥和模型的服务端状态，说明无法验证本机文件。

接入后分别读 changed、file_verified 或 entry_verified、post_check.state、test_state 和 runtime_verified。check_failed 说明只读检查未通过，尚未实测。unconfirmed 表示无法确认执行结果，不重试。skipped 表示测试未发起，按 test.error 解释原因。unchanged 表示连接未变。probe_succeeded 只能证明这次网关响应成功。probe_inconclusive、网络中断或超时可能已扣费，先核对历史，禁止自动重放。用户明确要求另测一次才使用 gateway_probe。

近 15 分钟最多 10 条历史按账号、Key、模型匹配，不能单凭时间认定具体客户端。上游 502 只报告阶段与次数，不能推断 DNS 或握手原因。无记录、无权限和监控不可用都不等于零消费。

单独的助手对话 chat 需要 paid_chat。直连实测 gateway_probe 需要已核实的本地恢复点和 API 密钥管理授权，不能用 chat 替代。CC Switch 发出的导入请求不能当作直连恢复点。

禁止直接读取或展示客户端配置、备份文件、进程环境和密钥。snapshot_ambiguous 时使用 gateway_status 返回的脱敏条目选择 backup_id。entry_verified 或 entry_matches 为真且文件有变化时，本模型条目仍匹配，不能据此建议回滚。

## 批量文本连通性

使用 models probe（本地 MCP 为 model_probe）只预览，不用 chat 循环试错。可传 --models ID1,ID2 或 --key-id 限定范围。先展示每项的模型、密钥编号、协议、预计次数和预估美元总额，以及跳过项。预估不是实际账单。未获付费调用权限或无可测项则停止。只有用户明确确认这份清单后才用 models probe --confirm PLAN_ID（MCP 仅传 confirm）。清单属于当前授权，最长 30 分钟，新预览替换旧清单。

仅 probe_succeeded 且 billable_call_verified 为真算验证通过。skipped 表示未调用。probe_inconclusive、空回复、超时和中断不能证明模型不可用，可能已有花费，禁止自动补测。汇总时区分组合数和去重模型数。
