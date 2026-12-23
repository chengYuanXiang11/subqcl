# WorkBuddy

目标 workbuddy。直连使用 Chat Completions 完整路径。显示“模型 ID · 密钥名”。新增只追加不同模型，换钥只操作选定行。多模型时保留该行 backup_id。用户切换后原会话可能仍在排队，先停止旧轮次，再用新对话核验。完整流响应需要有效文字和结束事件。

只用 gateway_status、gateway_diagnose 核对配置，禁止读取或打印 models.json、备份、环境变量或凭据。新增另一模型可能改变整份文件，entry_verified 或 entry_matches 为真时无需为此恢复。
