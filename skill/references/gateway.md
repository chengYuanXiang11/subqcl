# 模型接入

先区分目标。用户要求接入当前项目时，检查项目中真正发起请求的服务端代码、供应商配置和测试。按需读取本站 /docs/ai.json，保留原服务与默认值，凭据只留服务端，缺少必要信息再问。本机 CLI 可用 gateway_check（target=project）做只读预检。不能把其他客户端的授权当作项目凭据。已具备项目授权时可用 /v1/models 核对目录。用项目测试或离线配置检查验证改动，未实测要说明。安装 Skill、检查 MCP 或写入记忆都不能证明项目已接入。

配置客户端模型时先查 gateway_status。选择密钥前按[模型与价格](models.md)逐页核对，优先展示密钥名称和适用价。已选方式可用时沿用。仅能在 gateway_check 返回的 choices 中选择。现有配置由其他工具管理时避免双写。新接入有实质选择才询问。确定模型和 Key 后按准确的 target、mode、model、key_id 预检。WorkBuddy 新增 DeepSeek 时保留原有 GLM。其他客户端以[对应说明](../SKILL.md)为准，无法增量时保留原配置并说明可选途径。

direct 预检通过后才用 key_configure。需要 API 密钥管理时展示本人设备链接。用户要求不花钱、只配置时，key_configure 或 gateway_rotate 传 skip_probe=true（CLI 用 --skip-probe），仅只读核对。未要求跳过且模块已授予时，直接写入后自动做只读检查和一次小额测试，仅限有变化且可验证的受支持模型。价格无法估算、预估超过 USD 0.01 或前置检查失败时跳过付费测试。不要因未拿到结果再次发起收费调用。

CC Switch 由 gateway_check 检查。handler 为 registered 且有本站确认链接时，请本人确认后在供应商列表核实。仅新增时保留原默认，任务到此结束。旧配置不证明已安装；无法唤起时先提供 ccswitch_hint 中的一项修复建议和安装入口，不自行扫描目录、读取管理器数据库或改用直连。发出请求不代表导入成功，导入不代表启用。manual 只给操作步骤。
