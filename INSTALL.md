# TOK 助手 0.7.0 · 开发站

保留用户交代的任务。安装只连接助手，不更改模型或密钥，不发起付费推理。只问方法时直接说明。

## 1. 复用或安装

核对站点 https://subaihubda.koudingvip.com 和当前客户端。已有相同账号连接时复用。已有远程 OAuth 走第 3 节。支持本机命令时使用 CLI 与本地 tok-local。仅在请求安装或更新时安装组件。

用 subqcl --help 核对站点和版本。本版要求 0.7.0。缺失或版本不符时，按用户的安装或更新请求运行 `npm install -g subqcl@0.7.0-beta.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`。无 Node 时用同站点 /downloads/subqcl/manifest.json 对应原生包并校验 SHA-256。执行 `subqcl install --client <client>`，按实际宿主选择 workbuddy、codex、claude、opencode、gemini 或 cursor。该命令安装配套 Skill 和本地 MCP。遇到 host_managed_mcp 时，先用 `subqcl skills install --client codex` 安装 Skill，再用宿主管理工具注册 MCP。核对当前会话 tok-local 的 gateway_status.version 为 0.7.0。版本不符或工具缺失时只用已核实的 CLI 继续，不用旧工具。

## 2. 本机设备授权

先执行 subqcl status。authorized 直接继续，authorization_pending 复用原申请。只有用户要求连接且 not_authorized 时才执行 subqcl login --start。

先在聊天展示 [打开 TOK 授权页](verification_uri_complete)，另附备用地址 verification_uri（https://subaihubda.koudingvip.com/devices）、配对码 user_code、期限 expires_at。使用本次返回值。打不开时请本人打开备用地址输入配对码，核对设备和权限，点「确认授权」。不得索取验证码、密钥或回调地址。

消息能即时送达时执行 subqcl login --resume。无法即时展示时先结束本轮，用户返回后核对原申请再继续。device_busy 时回到已有进程，过期或拒绝就停止，只有本人要求时重新配对。已授权且本地 MCP 暂未加载时可用 CLI 继续原查询。

## 3. 仅远程入口

没有本地命令时可连接 https://subaihubda.koudingvip.com/mcp（Streamable HTTP）。用宿主 OAuth 完成一次授权。检查 connection_status。若会话未加载工具，保留原任务并提示新开会话，不另起登录。

## 4. 完成原任务

查余额用 wallet，权限不足且有 balance 时仅报告其可见字段。今天分模型消费用 report，group_by=model，报告 actual_cost 美元，usage 只查合计。失败或缺权限逐项说明。只安装时无需查询。后续模型操作按 [Skill](/skills/subqcl/SKILL.md) 读取对应章节。
