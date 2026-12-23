# 模型接入

先查 gateway_status。选择密钥前按[模型与价格](models.md)逐页核对，优先展示密钥名称和适用价。已选方式可用时沿用。仅能在 gateway_check 返回的 choices 中选择。现有配置由其他工具管理时避免双写。新接入有实质选择才询问。确定模型和 Key 后按准确的 target、mode、model、key_id 预检。WorkBuddy 新增 DeepSeek 时保留原有 GLM。其他客户端以[对应说明](../SKILL.md)为准，无法增量时保留原配置并说明可选途径。

direct 预检通过后才用 key_configure。需要 API 密钥管理时展示本人设备链接。用户要求不花钱、只配置时，key_configure 或 gateway_rotate 传 skip_probe=true（CLI 用 --skip-probe），仅只读核对。未要求跳过且模块已授予时，直接写入后自动做只读检查和一次小额测试，仅限有变化且可验证的受支持模型。价格无法估算、预估超过 USD 0.01 或前置检查失败时跳过付费测试。不要因未拿到结果再次发起收费调用。

ccswitch_handler=registered 且预检返回本站链接时，交由本人在网页确认导入。缺失时提供官方安装链接及可用方式。不要生成含密钥的 URL。收到打开请求、成功导入、启用和实际运行分别报告。manual 只提供说明。项目接入仅应明确要求读取同站点 /docs/ai.json，先核对 /v1/models，凭据只留服务端。
