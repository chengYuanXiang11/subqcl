# 客户端接入

先识别运行助手的宿主、操作系统和用户指定的目标。安装助手只针对当前宿主。修改模型时优先用户明确指定的客户端。多个候选无法区分才询问。使用 install --help 的客户端编号。

- Codex CLI / Desktop 分别使用 codex / codex-desktop。Claude Code 用 claude，Claude Desktop 用 claude-desktop，后者只注册本地 MCP，重启应用核对工具列表。
- VS Code 默认用户配置用 vscode，在 MCP 服务器列表核对启用状态。GitHub Copilot 的模型设置与 VS Code MCP 分开处理。自定义配置、远程工作区或 JSONC 交给宿主管理。
- GitHub Copilot CLI 用 copilot-cli，和 VS Code 的个人配置分开。
- CodeBuddy CLI、Qoder CLI 用 codebuddy-cli、qoder-cli。它们的 IDE 版和 TRAE、Cline、Roo、Kilo、Continue、JetBrains、Zed、T3 使用各自宿主的 MCP 管理入口。不要写入其他插件的配置。Windsurf 经典版用 windsurf，只注册 MCP。
- OpenClaw 默认个人配置用 openclaw，自定义配置或含引用时由宿主处理。Hermes、Pi、Kimi、Goose、Qwen、Aider、Antigravity 等先检查本版本支持的工具与模型协议。
- Cherry Studio、Chatbox、ChatWise、5ire 等先核对 MCP 设置。网页、Dify、n8n、Open WebUI 等只在具备远程 MCP 与 OAuth 时使用本站 /mcp。
- manual_setup_required 表示未写入。支持 stdio 时在当前宿主注册返回的 server_name、程序绝对路径与完整 args。仅支持远程时用同站点 OAuth。没有兼容入口就明确说明，不伪造安装或切换成功。

接入模型先看 gateway_check 的 choices。手动配置仅引导用户在目标应用操作。CC Switch 导入必须本人确认并启用，完成后重启目标客户端，在新会话核实提供商和模型。
