# Codex

区分执行助手与目标应用。用户未指定且不能判断时，只问使用终端还是桌面端。已有 CC Switch 管理时优先复用，勿双写。遇 host_managed_mcp 用宿主入口，T3 只通过 t3_mcp_server_update 管理 MCP。

- 终端用 codex，使用独立 Responses 配置。按返回的 launch 启动（默认 codex --profile tok），新会话用 /status 确认提供商和模型。
- 桌面端用 codex-desktop。只注册可选提供商，保留当前默认值。写入后提示完全退出、重新打开 Codex，在模型提供商中选择返回的 provider，再新建会话选择目标模型。没有对应选项时核对版本、CODEX_HOME 和配置来源，不覆盖旧配置。
- 仅连接助手时不提示切换模型。只有实际验证当前客户端后才能说已生效。接口测试通过时仍单列客户端状态。
