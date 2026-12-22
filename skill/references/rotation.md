# 保留模型，只换密钥

从 gateway_status 确认站点、目标客户端、模型以及 active 恢复点。通常核对 files_match；WorkBuddy 多模型按指定模型的 entry_matches 判断，单条匹配可以成立，即使整份文件已经追加其他模型。不得把最新写入的条目当作当前模型。

选择新密钥前按[模型与价格](models.md)比价。env 仅支持原密钥 ID 重置后的更新，不能切换到其他 ID。调用 gateway_rotate，传该条 backup_id、target 和本人选中的新 key_id。原密钥重置后也可传原编号。保留其他条目。不重新安装，不删除旧密钥。密钥模块在有效期内复用。检查 changed、post_check、test_state、rollback。手动条目和 CC Switch 条目交原管理方处理。
