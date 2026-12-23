# 选择模型与密钥

查支持模型、个人报价和折扣先用 model_offers(compact=true)。CLI 使用 `subqcl models offers --compact`。offer_groups 中的 models 共用 quote，完整档位在 quote.price.tiers。仅在用户需要逐项明细时使用默认展开视图，按指定 Key 限定范围用 --key-id，模糊查用 --search。JSON 位置参数同样可用。翻到 more=false，按 group_id 和 model_id 合并各页 key_ids，失败的 Key 标注未核实。catalog 表示本人可见目录，key_ids 仅表示网关可见，不能承诺实测可用。缺价时展示 price_status，禁止改关键词循环或查历史账单补价。工具不可用才回退到旧版查询。

price.tiers 中 standard_input/output 是渠道基价，input/output 是已计倍率的适用价，单位美元/百万 Token。input_ratio_to_official 与 output_ratio_to_official 分别为适用价除以对应档官方价，0.8 表示八折，缺少同口径基准时写无法计算。effective_multiplier 是渠道综合倍率，不可直接当作相对厂商的折扣。估算先核对上下文档位、币种、缓存和分时条件，列明输入、输出和总额。仅提供用户可见报价，不推测采购成本、利润和内部限额。

单模型配置前按完整模型 ID 调用 available_models，search 保留精确大小写。检查 selection.candidates 和 more，逐页汇总，保留不同的 key_id。只有一个已核实候选且没有失败、缺页、价格疑问时直接采用。多候选即使同价也请本人选择。仅前缀相似不能代替精确 ID。

向用户优先展示密钥名称、渠道或分组、输入及输出价格，按 USD / 百万 Token 标注，重名或名称被隐藏时再附编号。price.tiers 是当前时间的适用单价，已含倍率，不能再乘。保留阶梯、分时和订阅高峰条件，price_status=unavailable 写“未核实”，不能猜测免费或推荐最低价。模型可见只说明有候选。按用户选中的名称映射回唯一的 key_id，严禁按名称相似度挑选。
