# subqcl 0.6.0-beta.0 · TOK 开发站

此预览版封装原生 CLI 0.6.0。请使用测试账号，服务端可能尚未支持全部功能。新授权默认只读，密钥管理和付费调用在设备管理中单独开启，授权前请核对范围。

安装说明见 [npm 使用指南](npm/README.md)，也可以使用 [GitHub Releases](https://github.com/chengYuanXiang11/subqcl/releases) 中与平台匹配的安装包。可选的 [Skill](skill/SKILL.md) 随包提供，安装前可自行审阅。

独立 Go 程序，CLI 与本机 stdio MCP 共用权限、登录状态和业务方法。此构建固定连接 https://subaihubda.koudingvip.com，需要服务端和网页均支持 0.5。使用原生客户端无需 Node.js、Go 或 SubQA。project 模式需要 Git 检查忽略规则。发布包包含程序、说明和可选 Skill，未签名，校验值见发行清单。

## 接入完成后与故障排查

- 用户要求只更新已接入客户端的密钥时，保留目标和模型，禁止重新安装。先查 gateway status，核对当前 files_match=true 的 backup_id，WorkBuddy 多模型时仅可按明确的模型和 entry_matches=true 的条目选择。调用 gateway_rotate 或 `subqcl gateway rotate '{"target":"workbuddy","backup_id":"<当前恢复点>","key_id":181}'`，新编号必须由本人指定，原编号重置时传原编号。展示新旧编号和一次性确认链接并运行 wait_command。此操作不创建、重置或停用服务端密钥。手工或 CC Switch 配置由原管理方更新。离线回退只恢复文件，已停用的密钥无法恢复使用。

- 密钥编号 key_id、用户自定义密钥名 key_name、分组 group_name 和模型 ID model_id 分栏展示。名称仅作标签。新接入先按完整模型 ID 调 available_models，核对 selection.candidates，more 时继续翻页，部分失败不能推断唯一。若有多个候选，展示编号、名称和分组请用户选择，不按名字、列表顺序或推测折扣选。排障优先沿用当前客户端已配置的编号，另选密钥属于切换配置，须本人明确选择。

- 遇到卡住、没有响应、测试连接或费用异常，先用 `subqcl gateway diagnose workbuddy`，按实际客户端替换。也可用 gateway_diagnose。仅使用匹配该客户端、站点和文件的恢复点。多个恢复点先核对 gateway status，按用户确认的 backup_id 查询。禁止从 .zshrc、环境变量、别的客户端找替代密钥，禁止改用其他分组测试。无法确定时停止。
- 能逐行显示 CLI 输出时，可使用 `subqcl gateway connect '<直连 JSON>' --wait`，先发出首行授权链接，该进程会等待并继续，无需再启动第二个等待命令。
- 直接配置返回 confirmation_required 后，立即将 url 作为「打开 TOK 授权页面」可点击链接发给用户，注明设备、密钥编号、模型、有效期和点击「允许一次并继续配置」。随即执行 `subqcl gateway wait <request_id>`，无需聊天回复批准。不能持续等待的宿主保留原申请，再次交互时用原 wait_command 继续。仅有本地 MCP 的宿主用 approval_status 检查，approved 后仅用同一 request_id、原参数调用一次对应工具。拒绝、超时或冲突要停止。
- 写入后自动检查已配置目标的凭据、模型可见性和协议。分开汇报文件、post_check、运行时与实测状态。只读检查无需付费。向用户提供可选的「测试一次」和 rollback 恢复命令。用户明确要求实测时运行 `subqcl gateway probe workbuddy`，只展示请求对应的付费确认页和预估费用，确认后由 wait_command 完成。一次固定短消息，最多请求 16 个输出 Token，预估超过 USD 0.01 或价格不可用时停止；实际费用按用量结算。不需要长期开通付费调用。超时或结果不明不要重试、换 Key 或改用 chat。
- history 只覆盖该密钥和模型最近 15 分钟的匹配记录，检查 HTTP 状态、阶段、首 Token 耗时和流式标记。no_matching_record、unavailable、not_permitted 分别表示暂无记录、监控不可用、未授权查询。不能把没有记录当作费用为零或请求未到达。网关测试不能证明宿主已加载或流式工具可用。客户端排队卡住时建议停止当前轮次、恢复原模型并新开会话。
- CC Switch 仅在 ccswitch_handler=registered 时提供导入。未注册或未知时先给出可用的直连选项、官方安装页面（用户同意后安装并启动再检查）或手动说明。未知归属不得传递密钥，不自动改走直连。只有客户端确认后才能说已导入或启用。

## 安装并连接

在 https://subaihubda.koudingvip.com/ai-integration 复制一组指令交给 AI。首次本机接入会准备个人技能、授权 CLI，并在支持时用程序绝对路径和参数 `mcp` 注册 tok-local。若本地工具尚未加载，用已授权的 CLI 只读核验今日用量。已有远程授权或无法运行本机命令时使用下方远程流程。安装阶段不修改项目或发起付费调用。

## 使用本人的已有或新建密钥

默认不允许读取原文。仅在可信设备上，配对时勾选读取权限或到 https://subaihubda.koudingvip.com/profile/devices 对照 `subqcl status` 返回的设备编号开启。该权限允许这台设备读取本人所有有效密钥。关闭权限或撤销设备不会使已经保存的密钥失效。要停用密钥，请在密钥管理页单独操作。

指定 keys 列表或 key_create 返回的编号，以下示例使用 12。配置失败不要重复创建密钥。

- `subqcl key_configure '{"key_id":12,"target":"claude","model":"demo-model"}'` 合并写入 ~/.claude/settings.json 的个人 env。保留其他设置。已有不同密钥或地址时停止。请在客户端重新加载设置，项目设置可能有更高优先级。
- `subqcl key_configure '{"key_id":12}'` 保存 TOK_API_KEY 到 ~/.config/subqcl/keys/12.env。让项目服务端读取返回的文件路径，写入本身不会自动修改项目或当前终端环境。
- 仅限本人在私密的交互式终端中运行 `subqcl key_reveal '{"key_id":12}'` 查看原文。该命令拒绝管道和重定向，不作为 MCP 工具提供。不要让 AI 执行，不要记录或分享输出。
- 本地 MCP 仅提供 key_configure，结果为状态、路径、目标和编号。远程 MCP 继续使用密钥 ID。旧客户端可在网页「使用密钥」里自行复制。

## 配置其他客户端或项目

以下命令使用示例编号 12 和示例模型。以 `subqcl models '{"key_id":12}'` 的实际返回为准。

~~~sh
subqcl key_configure '{"key_id":12,"target":"codex","model":"demo-model"}'
subqcl key_configure '{"key_id":12,"target":"workbuddy","model":"demo-model"}'
subqcl key_configure '{"key_id":12,"target":"opencode","model":"demo-model"}'
subqcl key_configure '{"key_id":12,"target":"project","model":"demo-model"}'
~~~

- Codex CLI 写入个人目录的 tok.config.toml。运行 `codex --profile tok` 选择独立配置。保留原始 config.toml，使用 Responses 和命令认证，需支持命名配置文件和 auth.command 的版本。
- WorkBuddy 桌面版写入 ~/.workbuddy/models.json 的模型数组，选择 “TOK · 模型名” 使用。该客户端在本地配置中保存密钥原文。
- OpenCode 添加 tok 服务，沿用现有 provider 或 providers 结构。新文件默认使用 provider。若还有其他默认服务，请自行选择 tok/模型名。含注释的 JSONC 或多个配置文件冲突时不会自动覆盖。
- Codex 和 OpenCode 从 ~/.config/subqcl/keys 下的私有文件读取凭据。可识别用户目录内的 CODEX_HOME 和 XDG_CONFIG_HOME。现有地址、密钥或同名配置冲突时会停止。
- project 仅在当前目录的 .env.local 被 Git 忽略且未跟踪时写入。请先确认当前项目会读取该文件。添加 TOK_API_KEY、TOK_BASE_URL 和指定时的 TOK_MODEL，保留其他变量。也可以选择 env，只写用户私有文件。
- auto 根据当前宿主信号识别客户端。没有可靠信号或有多个信号时提示指定目标。没有指定 target 时仍使用 env。
- 改动原文件前会保存私有备份。备份可能含敏感内容，请勿分享。模型检查使用当前密钥的实际可见模型和授权分组路由，不发送计费请求。model_check 为 candidate 表示有协议候选，visible 表示仅检查了模型可见性，protocol_unverified 表示当前分组路由缺少协议依据，停止写入。

## 远程 MCP

兼容客户端可直接连接 https://subaihubda.koudingvip.com/mcp 并使用 OAuth，不依赖本机程序。远程与本地的授权独立。在个人设备管理中可以按客户端撤销。新版确认页可选 1 小时、24 小时、7 天、30 天或 90 天，默认选中 90 天。以实际确认页和服务端返回的到期时间为准。远程导出按页返回 CSV，单期报告限 1000 条。

若 OAuth 已完成，但当前会话未加载工具，请保留授权，在原客户端新开会话继续。不要通过额外进程、脚本或重新登录绕过会话限制。

## 连接

将程序安装到当前用户的可执行目录。先用 `subqcl status` 确认状态，已授权时复用。仅需选择一种等待方式。

- 直接操作终端时可用 `subqcl login --wait`。首行 JSON 包含配对链接 verification_uri_complete 和配对码 user_code。本人在浏览器核对并确认后，进程自动输出授权结果。已有授权时只输出一行结果。
- AI 对话中用 `subqcl login --start` 取链接。先在聊天中发送可点击的完整链接、配对码、截止时间和备用地址。打不开时，请本人用手机或电脑打开 https://subaihubda.koudingvip.com/devices ，登录后手动输入配对码并核对账号和权限，再点「确认授权」。消息能即时显示才执行 `subqcl login --resume`，否则先结束回复，等本人回复“已确认”后再继续。无需回传地址或验证码。原有 `login` 和 `login --no-open` 保持 --start 行为。

只在收到 authorized 后运行 `subqcl me`，查询今日用量可用 `subqcl usage`。等待期间不要并发启动第二个进程。中断后可用 --resume 继续原申请，拒绝或过期后停止。配对有效五分钟，新版授权默认 90 天。访问凭证按需轮换，旧授权的到期时间不会改变。使用 `subqcl status` 和 `subqcl revoke` 查看状态与撤销。断网时从个人资料的授权管理页复核。

只能在可信机器使用。当前用户的 ~/.config/subqcl/session.json 包含未加密的设备凭据，macOS/Linux 的目录及文件权限为 0700/0600，Windows 依赖本人用户目录 ACL。同一个操作系统账号的工具共用授权。若没有登录或已过期，请重新申请。不要分享登录文件。

## 命令与 MCP

在支持本地 MCP 的客户端中选择实际安装的可执行文件，参数是单个 `mcp`，传输方式为 stdio，不需要额外的端口或令牌。使用 `subqcl --help` 查看命令，`subqcl report --help` 等可查看参数。JSON 输出写入 stdout，失败信息写入 stderr。MCP 和 CLI 不能绕过客户端自身的审批策略。

~~~sh
subqcl me
subqcl balance
subqcl usage
subqcl groups
subqcl keys
subqcl models '{"key_id":12}'
subqcl records '{"key_id":12,"page":1}'
subqcl report '{"group_by":"model","start":"2026-12-08T00:00:00+08:00","end":"2026-12-15T00:00:00+08:00","baseline_start":"2026-12-01T00:00:00+08:00","baseline_end":"2026-12-08T00:00:00+08:00"}'
subqcl export '{"key_id":12}'
~~~

默认上海时间当天。报表统计最多 10000 条，明细每页 100 条，endpoint 在该页本地筛选。对比报告按实际费用排序，列出前 50 组，合计覆盖全量。CSV 保存在本人配置目录的 exports 子目录。报表中 total_cost 表示标准费用，actual_cost 表示实际扣费，单位美元。多任务共用密钥时只按密钥汇总。

查看已有密钥请由本人在 https://subaihubda.koudingvip.com/keys 按编号点「使用密钥」。keys 和 key_create 均不返回密钥原文。请勿为查看而重复创建。keys 只接受可选 page，models 需要传列表中的编号作为 key_id。参数错误时先查看返回的 usage 或运行 subqcl models --help。

key_create 接受 name、group_id 和可选 quota。key_update 可改名称、组、状态和额度，key_delete 按 key_id 删除。chat 按 key_id、model、prompt 和可选 max_tokens 调用原有非流式聊天接口，真实扣费。使用 `subqcl chat -` 通过 stdin 传 JSON，避免将提示词放进命令行历史。本人授权范围内不再单次弹窗，禁止自动重放结果未知的写入和付费请求。

管理员使用 admin_credit、admin_enable、admin_disable 提出对普通用户的变更，参数为 target_id，增加余额另需 amount 美元字符串。需由同一管理员本人在网页二次确认。没有管理员权限直接拒绝。设备本身没有后台管理员凭据。

## 构建

源码构建需要 Go 1.25+。执行 `go test ./...` 和 `./release.sh`，生成五个平台的包与 manifest.json。npm 打包和隔离验收见 [构建说明](npm/BUILD.md)。


## 0.6.0 开发站功能

用 `subqcl capabilities` 核对服务能力。旧设备请在「个人资料 → 设备管理」中核对财务、写入和付费权限。服务端升级后不会自动开放这些权限。
钱包使用 `wallet`，订单使用 `recharges`，兑换及调整历史使用 `transactions` 或同源的 `redeem_history`，消费账单使用 `billing`。订单与实际入账可能对应同一笔资金，不能相加。另有 `quotas`、`subscriptions`、`available_models`、`pricing`、`diagnose`。参数见各命令 --help。

本地 `key_configure` 返回 confirmation_required 后，本人在设备页核对并允许一次，客户端通过 wait_command 等待本人确认并继续。无需打开长期密钥读取权限。确认会将该密钥交付给设备，客户端声明的用途无法约束其后续使用。拒绝或过期时请停止，撤销设备不会使保存的密钥失效。配置写入和真实调用分别验证。

### 检查和维护

`subqcl doctor` 显示本地版本和连接状态，已连接时核实服务端能力。`subqcl permissions` 显示当前设备授权。`subqcl update --check` 只检查，`subqcl update` 在临时目录先验证新包与原生程序，再替换全局 npm 安装。`subqcl uninstall` 仅给出卸载说明。卸载前如需撤销，请执行 `subqcl revoke`，按客户端分别移除对应的 tok-local 和个人 Skill。撤销设备后请单独停用不再使用的密钥。

## 网关与离线恢复

[中文接入指南](https://github.com/chengYuanXiang11/subqcl/blob/v0.6.0-beta.0/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.6.0-beta.0/INSTALL.en.md)

安装助手不会修改模型。运行 `subqcl gateway status` 检查本机恢复点；文件匹配不能证明进程已切换。用 `subqcl gateway check '{"target":"codex"}'` 查看选择，明确接入方式后提供 mode、key_id 和 model 重新预检。可用 `subqcl gateway remember codex ccswitch` 保存偏好，clear 可清除。

- direct 预检后按需执行 key_configure。文件校验通过后保存 rollback 命令和 restore_file 路径。Codex 使用独立 Profile，不影响原默认配置。
- ccswitch 由登录后的用户在站点复核，浏览器通过本机协议将密钥交给 CC Switch。请确认本机已安装可信客户端、关闭导入后自动启用，WorkBuddy 需 CC Switch 4.0.38 或以上。原供应商请在 CC Switch 中切回。
- manual 仅显示说明，不写入模型配置。不要分享含密钥的 URL、配置或备份。

退出客户端后，使用 `subqcl backup list` 查看恢复点，再用 `subqcl rollback --id <编号>`、`subqcl rollback --target codex` 或 `subqcl rollback` 恢复指定或最近一次直连。也可在个人 backups 目录运行本次独立的 restore-*.command、.cmd 或 .sh。请保留同目录的恢复程序及私有文件。无需网络、原 CLI 或有效登录。后续编辑冲突时停止。共享凭据先恢复较新的关联配置。仅支持从 0.5.0 起由 CLI 创建的恢复点，回退不撤销账号或密钥。

## 0.6.0 安装、诊断和网关

- 仅在用户明确要求安装时，使用 `subqcl install --client workbuddy`，或 `npx --yes subqcl@0.6.0-beta.0 install --client workbuddy`。把 workbuddy 换成实际宿主，支持 codex、claude、workbuddy、gemini、opencode、cursor。没有唯一宿主时先询问，不扫描其他客户端。T3 的 MCP 注册交给宿主工具。安装助手不改模型、不自动收费。
- `subqcl setup --client workbuddy` 会安装并复用或发起设备授权。若返回 connection.state=authorization_pending，立即按下文展示本次配对信息，不要再次申请。若已配对，沿用原身份。
- 可单独运行 skills install、skills sync、mcp install、mcp repair、mcp check 或 doctor，均支持 --client。只同步已知旧版本，保留自定义 Skill 及同名第三方服务。有冲突就停止，不删除其他服务。update --check 查询 npm beta；update 只升级 npm 全局安装，完成后重跑 install 同步选定宿主。
- 本地 MCP 握手、工具列表及只读检查通过，仍需宿主会话能实际调用才算加载。明确已授权且仅本地工具未加载时，直接用 CLI 完成原查询，简述结果。有必要才提示重开会话。远程 MCP 不借用本地授权。不要把服务启动或配置成功说成已在当前会话加载。
- 网关单独选择。先查 model_capabilities，使用本人 Key 的分组路由。公开目录不决定私有模型权限。gateway connect 接受与 gateway check 一样的参数；未指定方式时返回选择。仅在用户明确选择直连后写入。gateway verify 核对配置和候选协议，gateway disconnect --target codex 从直连恢复点回退。不会自动付费验证。
- CC Switch 以 4.0.60 导入格式为准，支持 claude、claude-desktop、codex、gemini、agy、grokbuild、opencode、openclaw、hermes、pi、mcode、kimi、dsh、omp、copilot、workbuddy、zcode。只能由用户在授权页面确认导入。Cursor、Windsurf、Trae、Cline、Roo、CodeBuddy、Qoder、VS Code 走手动说明，不伪造 CC Switch 入口。确认目标、原有供应商、备份和回退能力。应用版本及本地路由可能影响最终启用。
