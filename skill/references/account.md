# 账户与授权

仅连接或排障时查 status，已有授权直接继续。只有用户请求连接且未授权时才发起 login --start。待确认时立即把 verification_uri_complete、备用 verification_uri、user_code、expires_at 告知本人，结束当前轮次。用户在浏览器核对账号和权限并自行确认。无需发送任何凭据、验证码或回调。不要读取令牌文件。

本人确认后直接执行原只读查询。只想核实状态时用 status 或 login --resume 一次。未到 retry_at 不请求服务器，仍待确认则复用原链接，不调用 sleep、不自动重试、不重复登录。login --wait 仅供实时终端。过期、拒绝或配对变化时停止。写入和付费操作不会自动接续。device_busy 表示设备被占用，不代表退出。

设备页提供财务、API 密钥管理、模型调用。普通查询无需打开密钥管理。模块关闭时只提示缺失模块及返回的本设备入口。网页开通后复查状态，继续原任务。不要把口头同意当作设备授权。设备授权与写入客户端的 API Key 有效期各自独立。

## 版本提醒

- 普通调用由程序检查。仅在 meta.update.notify 为 true 且 action 为 offer_update 时，在答复末尾写当前版、新版和已有的 highlights，询问是否更新。无更新或检查失败不提。action 为 reconnect 时仅提示核对客户端并重连，不重复升级。
- 用户主动问版本时用 `subqcl update --check --client <client>`，或用本地 update_notice 传 action=check。仅在确有版本不兼容证据时说明受影响功能。避免把授权、网络或服务器错误归因于版本。
- 本人选稍后或跳过时，用 update_notice 传 action=later 或 skip 及提醒中的 version。CLI 可用 `subqcl update --later <version>` 或 `subqcl update --skip <version>`。稍后为 7 天，跳过仅限该版。
- 本人明确同意更新后，用当前站点的 `subqcl update --client <client>`。只在当前宿主明确时执行。按返回结果分别核对 CLI、Skill 和 MCP。若只支持远程工具，不能声称已更新本机。宿主管理注册时沿用宿主入口，不直接修改设置。若需要重连或重启，说明后等待新会话验证，不重复授权或发起付费测试。
