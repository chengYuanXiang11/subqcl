# 费用与余额

wallet 一次返回 account_id、as_of、可用额、现金、授信、已用和剩余信用及冻结。available 已含可用信用，不能重复相加。只有 balance 权限时只报能看到的字段。用 usage 查今天合计，用 report 按 model 分列，均以 actual_cost 和美元为准，默认上海时间。部分失败单独说明，不能填零。

只问平台是否支持退款时，无需读取个人账单。TOK 支持有条件的订单退款，用户可在本站「我的订单」查看申请入口。本人已完成的余额充值订单需满足渠道和资金条件。可直接用个人助手查资格和申请，无需跳转网页办理。

- 明确本人订单后用 orders refund-check --order-id ID（MCP 为 order_refund_check）。只问能否退款或金额时停在此步。eligible 仅说明订单资格。estimated_refund_cash 是试算，confirmed_refund_cash 是已核实的退款现金，按 currency 报告。空值表示未知。申请不扣款，不能承诺银行卡到账时间。
- 仅本人明确要求申请整笔订单、目标唯一并给出理由时，用 orders refund-request --order-id ID --reason 理由（MCP 为 order_refund_request）。需要敏感授权。只要求退部分金额时不要整单申请。REFUND_REQUESTED 表示已申请，不能报退款成功。中断、重复或结果不明时查同站同账号原订单状态，禁止重提。工具缺失、无权限或没有历史订单都不能证明平台不支持退款。订单退款也不能证明支持提现。

查本人退款记录用 recharges 核对状态。区分申请中、处理中、失败、部分退款和已退款。refund_amount 可表示申请或累计退款额度，不能直接汇总为已退现金。没有核实原路退款现金时明确说明金额未知。不能用实付、可用余额或赠送额度推算。不得切换到管理员身份代办。

充值订单查 recharges。实际入账、兑换或调账查 transactions，消费账单查 billing，套餐查 subscriptions，平台限制查 quotas。用户要求明细时再查 records。分开呈现订单支付币种与账户美元。已写入的 Key 直连消费和助手 chat 的授权来源不同。

查单 Key 用 report 带 key_id，不能改用账户总额。账单用 billing，按明确时区和起止时间查 summary、breakdown 或 entries。分组维度可用 model_group、day_model_group。信用额度用 billing_type=credit，钱包用 balance，未分组用 ungrouped=true。翻页保留原条件及时间边界，沿用 next_cursor，不混用页码。历史扣费只按当时的账单解释，指标缺失时列已知小计和覆盖警告，不报零。去重请求数取汇总，缓存创建和读取分列。

只查总额时用 billing --kind summary，结果满足请求就停止，不例行查 report 或用脚本复算。按自然月取当地月初至下月月初，勿用近 30 日替代。

查明细用 billing --kind entries 或 records。查询成功即停止，含 0 条也保留覆盖说明，不例行补查 breakdown、usage、report 或 help all。覆盖不完整不能断言没有消费。

仅用户要求时导出。CLI 用 billing export --start START --end END --timezone Asia/Shanghai --wait。默认包含所有付款方式。仅用户明确指定时加 --billing-type，可选 balance、subscription、cash、credit。--wait 放最后，由 CLI 等待，不自行 sleep。轮询失败时检查 stderr 的 poll_error 和 export_id。超时后仅用 billing export --export-id ID --wait 继续。MCP 的 billing_export 不传 --wait，首次传筛选条件，之后按 poll_after_seconds 间隔仅传 export_id 查进度。若未取得任务编号且创建结果不明，先核对任务，不重建。完成后本地 CLI 或 MCP 自动保存 ZIP 到下载目录。可传 --save NAME.zip 指定新文件名，不覆盖已有文件。默认文件名重复时仅复用已核验内容一致的文件，出现 file_exists 时请本人核对同名文件，不要将未核实的文件发给用户。返回 file 后直接向本人展示附件，不读取明细。远程或本机未保存时提供 download_page，请本人登录下载。不要反复创建或用用量 CSV 替代账单。导出本人账单需财务与用量权限。空账单说明查询范围和行数。权限不足时区分设备授权和业务 API Key 的账单查询开关，不代开，不查其他账号。

download_available=false 时保留任务编号，说明文件暂不可用，不重新创建。其余完成的任务提供下载入口，不重新拉取全部明细制作工作簿，除非用户明确要求自定义文件。账号限额用 quotas。rpm 和 tpm 为 0 表示该层未设置上限，仍受其他限制；指定分组时用 group_id 查询实际适用的每分钟请求上限。不要按账号值推断平台总量。
