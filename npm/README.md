# subqcl · TOK 开发站个人助手

Beta 版固定连接 [TOK 开发站](https://subaihubda.koudingvip.com)。请使用测试账号。此包提供独立命令行和本地 stdio MCP，安装不会自动登录或发起模型调用。

## 接入完成后与故障排查

- 用户要求只更新已接入客户端的密钥时，保留目标和模型，禁止重新安装。先查 gateway status，核对当前 files_match=true 的 backup_id，WorkBuddy 多模型时仅可按明确的模型和 entry_matches=true 的条目选择。调用 gateway_rotate 或 `subqcl gateway rotate '{"target":"workbuddy","backup_id":"<当前恢复点>","key_id":181}'`，新编号必须由本人指定，原编号重置时传原编号。展示新旧编号和一次性确认链接并运行 wait_command。此操作不创建、重置或停用服务端密钥。手工或 CC Switch 配置由原管理方更新。离线回退只恢复文件，已停用的密钥无法恢复使用。

- 密钥编号 key_id、用户自定义密钥名 key_name、分组 group_name 和模型 ID model_id 分栏展示。名称仅作标签。新接入先按完整模型 ID 调 available_models，核对 selection.candidates，more 时继续翻页，部分失败不能推断唯一。若有多个候选，展示编号、名称和分组请用户选择，不按名字、列表顺序或推测折扣选。排障优先沿用当前客户端已配置的编号，另选密钥属于切换配置，须本人明确选择。

- 遇到卡住、没有响应、测试连接或费用异常，先用 `subqcl gateway diagnose workbuddy`，按实际客户端替换。也可用 gateway_diagnose。仅使用匹配该客户端、站点和文件的恢复点。多个恢复点先核对 gateway status，按用户确认的 backup_id 查询。禁止从 .zshrc、环境变量、别的客户端找替代密钥，禁止改用其他分组测试。无法确定时停止。
- 能逐行显示 CLI 输出时，可使用 `subqcl gateway connect '<直连 JSON>' --wait`，先发出首行授权链接，该进程会等待并继续，无需再启动第二个等待命令。
- 直接配置返回 confirmation_required 后，立即将 url 作为「打开 TOK 授权页面」可点击链接发给用户，注明设备、密钥编号、模型、有效期和点击「允许一次并继续配置」。随即执行 `subqcl gateway wait <request_id>`，无需聊天回复批准。不能持续等待的宿主保留原申请，再次交互时用原 wait_command 继续。仅有本地 MCP 的宿主用 approval_status 检查，approved 后仅用同一 request_id、原参数调用一次对应工具。拒绝、超时或冲突要停止。
- 写入后自动检查已配置目标的凭据、模型可见性和协议。分开汇报文件、post_check、运行时与实测状态。只读检查无需付费。向用户提供可选的「测试一次」和 rollback 恢复命令。用户明确要求实测时运行 `subqcl gateway probe workbuddy`，只展示请求对应的付费确认页和预估费用，确认后由 wait_command 完成。一次固定短消息，最多请求 16 个输出 Token，预估超过 USD 0.01 或价格不可用时停止；实际费用按用量结算。不需要长期开通付费调用。超时或结果不明不要重试、换 Key 或改用 chat。
- history 只覆盖该密钥和模型最近 15 分钟的匹配记录，检查 HTTP 状态、阶段、首 Token 耗时和流式标记。no_matching_record、unavailable、not_permitted 分别表示暂无记录、监控不可用、未授权查询。不能把没有记录当作费用为零或请求未到达。网关测试不能证明宿主已加载或流式工具可用。客户端排队卡住时建议停止当前轮次、恢复原模型并新开会话。
- CC Switch 仅在 ccswitch_handler=registered 时提供导入。未注册或未知时先给出可用的直连选项、官方安装页面（用户同意后安装并启动再检查）或手动说明。未知归属不得传递密钥，不自动改走直连。只有客户端确认后才能说已导入或启用。

## 安装

需要 Node.js 18 或更新版本。支持 macOS、Linux 的 arm64 和 x64，以及 Windows x64。npm 会按当前系统和 CPU 安装一个对应的原生程序，无需安装 Go。没有 Node.js 时可以在 [GitHub Releases](https://github.com/chengYuanXiang11/subqcl/releases/tag/v0.6.0-beta.0) 选择独立安装包。

```sh
npm install -g subqcl@beta --include=optional --ignore-scripts
subqcl --version
subqcl --help
subqcl status
```

也可以用 `npx --yes subqcl@beta --help` 试用。此 npm 预览包封装 0.6.0 原生程序，`--version` 显示 npm 包版本，`--help` 显示原生程序版本和站点。

主包附带可选的 `skill/SKILL.md`，可先审阅再导入。安装 npm 包不会自动修改个人技能目录或注册 MCP。

## 安装排查

主包和平台包必须为同一版本。若出现 `native_package_missing`，请检查 npm 是否禁用了可选依赖、镜像是否同步了对应平台的包。使用上方安装命令重新安装。跨系统复制 node_modules 无法代替在目标机器上安装。若版本或校验值不匹配，请停止使用并核对来源。启动器不会临时下载其他程序。

## 授权和查询

新授权默认只读。密钥管理和付费调用需由本人分别开启。默认不授予读取密钥原文的权限。如单独开启，此设备可读取本人所有有效密钥。关闭读取权限或撤销设备后，已配置的密钥仍需单独停用。服务端版本可能滞后，具体权限以授权页面为准。

在终端运行 `subqcl login --wait`，打开首行 JSON 中的 verification_uri_complete，在本人浏览器中核对站点、账号、配对码、权限和期限，再确认授权。保持命令运行直到返回 authorized。已有授权时直接复用。不要把回调地址、验证码、密钥或令牌发到聊天中。

AI 对话中用 `subqcl login --start` 取链接。先在聊天中发送可点击的完整链接、配对码、截止时间和备用地址。打不开时，请本人用手机或电脑打开 https://subaihubda.koudingvip.com/devices ，登录后手动输入配对码并核对账号和权限，再点「确认授权」。消息能即时显示才执行 `subqcl login --resume`，否则先结束回复，等本人回复“已确认”后再继续。无需回传地址或验证码。原有 `login` 和 `login --no-open` 保持 --start 行为。

```sh
subqcl me
subqcl usage
subqcl report '{"group_by":"model"}'
```

仅在可信设备和独立系统用户下使用。设备凭据保存在当前用户的 `~/.config/subqcl/session.json`。已授权的助手可以在授权范围内管理密钥、调用付费模型，实际调用可能产生费用。测试连接仅使用只读查询。退出请执行 `subqcl revoke`，也可在 [设备管理](https://subaihubda.koudingvip.com/profile/devices) 撤销。卸载软件不会自动撤销授权。

## MCP

本地 MCP 客户端使用 subqcl 的绝对路径，唯一参数为 `mcp`。它与 CLI 共用个人设备授权。支持远程 MCP 的客户端也可直接连接 `https://subaihubda.koudingvip.com/mcp`，该方式通过客户端自己的 OAuth 授权，不依赖本包。


## 0.6.0 开发站功能

用 `subqcl capabilities` 核对服务能力。旧设备请在「个人资料 → 设备管理」中核对财务、写入和付费权限。服务端升级后不会自动开放这些权限。
钱包使用 `wallet`，订单使用 `recharges`，兑换及调整历史使用 `transactions` 或同源的 `redeem_history`，消费账单使用 `billing`。订单与实际入账可能对应同一笔资金，不能相加。另有 `quotas`、`subscriptions`、`available_models`、`pricing`、`diagnose`。参数见各命令 --help。

本地 `key_configure` 返回 confirmation_required 后，本人在设备页核对并允许一次，客户端通过 wait_command 等待本人确认并继续。无需打开长期密钥读取权限。确认会将该密钥交付给设备，客户端声明的用途无法约束其后续使用。拒绝或过期时请停止，撤销设备不会使保存的密钥失效。配置写入和真实调用分别验证。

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
