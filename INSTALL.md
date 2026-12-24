# TOK 助手 0.12.0

保留原任务。安装仅连接助手，不切换模型、不改密钥、不调用付费模型。

## 1. 检查与安装

首次按接入指令核对站点。同会话、同账号、同程序沿用核验结果，切换或失效才重验。默认 https://tok.my。若指令明确指定环境，将相同参数放在下文每条 subqcl 命令的子命令前，使用该站点和相应的本地 MCP 名称。任何站点不一致都停止，不切换账号或回退到其他环境。复用同站点同账号的连接，已有远程 OAuth 走第 3 节。

有本机命令时，用 subqcl --help 检查站点和版本。缺失或旧版本且用户要求安装时执行 `npm install -g subqcl@0.12.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`。无 Node 时用本站 /downloads/subqcl/manifest.json 匹配平台并校验 SHA-256。不要降级。

安装并连接用 subqcl setup --client <client>，按 connection 状态继续。仅安装才用 subqcl install --client <client>。WorkBuddy 用 workbuddy，Cursor 用 cursor，区分 codex 与 codex-desktop、claude 与 claude-desktop。仅宿主未知时查 subqcl install --help。host_managed_mcp 时用 subqcl skills install --client codex 安装 Skill，再用宿主管理入口注册。核对本地 tok-local（指定站点时以 --help 返回为准）的 gateway_status.version 与 site。未加载时只用核实过的 CLI 继续，不能报告 MCP 已可用。

## 2. 本机授权

若安装结果未包含授权状态，执行 subqcl status。authorized 直接继续，authorization_pending 复用申请，只有 not_authorized 且本人要求连接时执行 subqcl login --start。

立即展示 [打开 TOK 授权页](verification_uri_complete)，另附 verification_uri、配对码 user_code、当地期限 expires_at。使用本次返回值。请本人在自己的浏览器确认，不代操作，不索取任何凭据或回调地址。

发出配对信息即结束本轮，禁止聊天中阻塞等待。本人确认后直接执行原只读请求，如 subqcl account overview，自动恢复原申请。仅核对连接时可用 subqcl login --resume 单次检查。未到 retry_at 时沿用原链接，勿轮询。device_busy 不代表退出。过期或拒绝则停止。

## 3. 远程授权

使用本站 /mcp（Streamable HTTP）与宿主原生 OAuth。本人授权后检查 connection_status。工具未加载时提示本人在同一客户端重连或新开会话，保留任务，不重新申请。

## 4. 完成原任务

先给结论，只列所需字段。只安装时不查询。已连接时，概况用 account_overview 一次获取账号、权限、授权期限、余额和今日分模型消费。账号用显示名和 ID，角色只看 role，不按设备权限推断。用白话展示权限，不输出字段名。仅查余额用 wallet，缺权限时只展示 balance 的可见字段。今日分模型消费使用 report、group_by=model 和 actual_cost 美元，usage 仅查合计。缺失数据注明原因。用户要求接入业务项目时检查项目代码和服务端配置，保留原服务，安装助手不代表项目已接入。


## 更新

常规查询无需检查版本。仅在 meta.update.notify 为 true 时于答复末尾简短提醒。本人同意后按[账户说明](/skills/subqcl/references/account.md)同步当前客户端，不跨站或重配模型。

## 命令参考

产品用法、业务规则和推理 API 示例优先按 Skill 查询官方手册（/docs/tok），用户限站时不跨站。个人数据直接查询，不播报计划、不例行检查版本、查帮助或下载文档。使用已安装的本地 Skill，参数不明先查命令帮助或当前工具定义。仍不清楚或用户明确要求时，按[查询规则](/skills/subqcl/references/account.md)只读本站对应的公开文档，不带凭据。

模型与折扣用 `subqcl models offers --all`，可指定 --key-id 或 --search。报价含密钥映射。比价用 subqcl models compare --input-tokens N --output-tokens M --runs R，直接使用返回的总价和差额。明确要求导出时用 subqcl billing export 加筛选参数，末尾放 --wait，中断仅凭原 export_id 续查。只下载 Skill 时从 tok-agent.zip 提取 subqcl 目录并保留所有引用，安装说明不会授予账户权限。

排障只用 gateway_status 和 gateway_diagnose，不读取含凭据的文件或环境变量。批量探测先用 subqcl models probe 预览，确认范围和费用后才执行。
