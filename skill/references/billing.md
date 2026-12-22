# 费用与余额

wallet 返回可用额、现金、授信、已用和剩余信用及冻结。available 已含可用信用，不能重复相加。只有 balance 权限时只报能看到的字段。用 usage 查今天合计，用 report 按 model 分列，均以 actual_cost 和美元为准，默认上海时间。部分失败单独说明，不能填零。

充值订单查 recharges。实际入账、兑换或调账查 transactions，消费账单查 billing，套餐查 subscriptions，平台限制查 quotas。用户要求明细时再查 records。分开呈现订单支付币种与账户美元。已写入的 Key 直连消费和助手 chat 的授权来源不同。
