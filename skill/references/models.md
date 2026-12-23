# 选择模型与密钥

仅问价格或推荐便宜模型时，按已知报价和密钥可见性回答，不自行假设用量、查协议或做付费测试。只在明确问客户端兼容性时核对所需能力。

模型报价用 model_offers(all=true) 或 `subqcl models offers --all`。每个 offer_groups 的 models 和 numbers 按位置对应，共用 quote。编号只属于当前展示的结果，下一轮使用编号前还原为完整模型、分组和密钥。编号有歧义时询问，配置前重新预检。不要将报价条数当成模型数量，按 coverage 展示。只有 next_page 非空且 next_action=next_page 才传 page（其他参数保持不变）。跨批按分组和模型合并密钥、重新连续编号，不累加批次内去重数。failed 表示查询失败，标未核实。可见不代表实测。只查指定 Key 传 key_id，按 key_ids 筛选，密钥名重复时附编号。

费用比较直接用 model_compare，传每次输入、输出 Token 和请求次数。CLI 用 models compare --input-tokens N --output-tokens M --runs R。指定模型用 --models ID1,ID2（完整 ID，英文逗号分隔），沿用指定的 --key-id。按 comparison 中的 per_request_usd、total_usd、difference_usd 和排序作答，不再调用 pricing 或用脚本复算。适用价已计入有效倍率，不能重复叠加。只比较相同条件下有报价且有可见密钥的模型，不把缺价当零。总价基于当前报价，缓存、其他计费方式和未来变价不在此估算内。

price.tiers 中 standard_input/output 是渠道基价，input/output 是已计倍率的适用价，单位美元/百万 Token。input_ratio_to_official 与 output_ratio_to_official 分别为适用价除以对应档官方价，0.8 表示八折，缺少同口径基准时写无法计算。effective_multiplier 是渠道综合倍率，不可直接当作相对厂商的折扣。估算先核对上下文档位、币种、缓存和分时条件，列明输入、输出和总额。仅提供用户可见报价，不推测采购成本、利润和内部限额。

单模型配置前按完整模型 ID 调用 available_models，search 保留精确大小写。检查 selection.candidates 和 more，逐页汇总，保留不同的 key_id。只有一个已核实候选且没有失败、缺页、价格疑问时直接采用。多候选即使同价也请本人选择。仅前缀相似不能代替精确 ID。

向用户优先展示密钥名称、渠道或分组、输入及输出价格，按 USD / 百万 Token 标注，重名或名称被隐藏时再附编号。price.tiers 是当前时间的适用单价，已含倍率，不能再乘。保留阶梯、分时和订阅高峰条件，price_status=unavailable 写“未核实”，不能猜测免费或推荐最低价。模型可见只说明有候选。按用户选中的名称映射回唯一的 key_id，严禁按名称相似度挑选。

只查报价时不要发起探测。批量文本连通性按[诊断](diagnosis.md)先列范围、次数、预估费用和跳过原因。用户确认前仅预览。
