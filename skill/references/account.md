# 账户与授权

先看 status。authorized 复用，authorization_pending 复用本次链接和期限；device_busy 表示有操作占用，不能据此判断退出。只有用户请求连接且未授权时才发起登录。中断后先复查状态，过期或被拒绝则停止。遇 invalid_grant 先查一次 status。只有明确未授权且用户要求连接，才重新配对。不要读取令牌文件。

设备页提供财务、API 密钥管理、模型调用。普通查询无需打开密钥管理。模块关闭时只提示缺失模块及返回的本设备入口。网页开通后复查状态，继续原任务。不要把口头同意当作设备授权。设备授权与写入客户端的 API Key 有效期各自独立。

## 版本提醒

- 普通调用由程序检查。仅在 meta.update.notify 为 true 且 action 为 offer_update 时，在答复末尾写当前版、新版和已有的 highlights，询问是否更新。无更新或检查失败不提。action 为 reconnect 时仅提示核对客户端并重连，不重复升级。
- 用户主动问版本时用 `subqcl update --check --client <client>`，或用本地 update_notice 传 action=check。仅在确有版本不兼容证据时说明受影响功能。避免把授权、网络或服务器错误归因于版本。
- 本人选稍后或跳过时，用 update_notice 传 action=later 或 skip 及提醒中的 version。CLI 可用 `subqcl update --later <version>` 或 `subqcl update --skip <version>`。稍后为 7 天，跳过仅限该版。
- 本人明确同意更新后，用当前站点的 `subqcl update --client <client>`。只在当前宿主明确时执行。按返回结果分别核对 CLI、Skill 和 MCP。若只支持远程工具，不能声称已更新本机。宿主管理注册时沿用宿主入口，不直接修改设置。若需要重连或重启，说明后等待新会话验证，不重复授权或发起付费测试。
