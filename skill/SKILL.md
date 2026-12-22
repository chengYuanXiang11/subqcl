---
name: subqcl
description: 使用 TOK 开发站的个人账号查今日用量、余额、模型费用或密钥，按需接入项目 API，连接或排查 subqcl CLI、本地 stdio MCP 和远程 tok MCP。用于本人授权范围内的操作。不用于团队测试或跨账号排查。
---

# TOK 个人助手

## 接入完成后与故障排查

- 用户要求只更新已接入客户端的密钥时，保留目标和模型，禁止重新安装。先查 gateway status，核对当前 files_match=true 的 backup_id，WorkBuddy 多模型时仅可按明确的模型和 entry_matches=true 的条目选择。调用 gateway_rotate 或 `subqcl gateway rotate '{"target":"workbuddy","backup_id":"<当前恢复点>","key_id":181}'`，新编号必须由本人指定，原编号重置时传原编号。展示新旧编号和一次性确认链接并运行 wait_command。此操作不创建、重置或停用服务端密钥。手工或 CC Switch 配置由原管理方更新。离线回退只恢复文件，已停用的密钥无法恢复使用。

- 密钥编号 key_id、用户自定义密钥名 key_name、分组 group_name 和模型 ID model_id 分栏展示。名称仅作标签。新接入先按完整模型 ID 调 available_models，核对 selection.candidates，more 时继续翻页，部分失败不能推断唯一。若有多个候选，展示编号、名称和分组请用户选择，不按名字、列表顺序或推测折扣选。排障优先沿用当前客户端已配置的编号，另选密钥属于切换配置，须本人明确选择。

- 遇到卡住、没有响应、测试连接或费用异常，先用 `subqcl gateway diagnose workbuddy`，按实际客户端替换。也可用 gateway_diagnose。仅使用匹配该客户端、站点和文件的恢复点。多个恢复点先核对 gateway status，按用户确认的 backup_id 查询。禁止从 .zshrc、环境变量、别的客户端找替代密钥，禁止改用其他分组测试。无法确定时停止。
- 能逐行显示 CLI 输出时，可使用 `subqcl gateway connect '<直连 JSON>' --wait`，先发出首行授权链接，该进程会等待并继续，无需再启动第二个等待命令。
- 直接配置返回 confirmation_required 后，立即将 url 作为「打开 TOK 授权页面」可点击链接发给用户，注明设备、密钥编号、模型、有效期和点击「允许一次并继续配置」。随即执行 `subqcl gateway wait <request_id>`，无需聊天回复批准。不能持续等待的宿主保留原申请，再次交互时用原 wait_command 继续。仅有本地 MCP 的宿主用 approval_status 检查，approved 后仅用同一 request_id、原参数调用一次对应工具。拒绝、超时或冲突要停止。
- 写入后自动检查已配置目标的凭据、模型可见性和协议。分开汇报文件、post_check、运行时与实测状态。只读检查无需付费。向用户提供可选的「测试一次」和 rollback 恢复命令。用户明确要求实测时运行 `subqcl gateway probe workbuddy`，只展示请求对应的付费确认页和预估费用，确认后由 wait_command 完成。一次固定短消息，最多请求 16 个输出 Token，预估超过 USD 0.01 或价格不可用时停止；实际费用按用量结算。不需要长期开通付费调用。超时或结果不明不要重试、换 Key 或改用 chat。
- history 只覆盖该密钥和模型最近 15 分钟的匹配记录，检查 HTTP 状态、阶段、首 Token 耗时和流式标记。no_matching_record、unavailable、not_permitted 分别表示暂无记录、监控不可用、未授权查询。不能把没有记录当作费用为零或请求未到达。网关测试不能证明宿主已加载或流式工具可用。客户端排队卡住时建议停止当前轮次、恢复原模型并新开会话。
- CC Switch 仅在 ccswitch_handler=registered 时提供导入。未注册或未知时先给出可用的直连选项、官方安装页面（用户同意后安装并启动再检查）或手动说明。未知归属不得传递密钥，不自动改走直连。只有客户端确认后才能说已导入或启用。

## 0.6.0 安装、诊断和网关

- 仅在用户明确要求安装时，使用 `subqcl install --client workbuddy`，或 `npx --yes subqcl@0.6.0-beta.0 install --client workbuddy`。把 workbuddy 换成实际宿主，支持 codex、claude、workbuddy、gemini、opencode、cursor。没有唯一宿主时先询问，不扫描其他客户端。T3 的 MCP 注册交给宿主工具。安装助手不改模型、不自动收费。
- `subqcl setup --client workbuddy` 会安装并复用或发起设备授权。若返回 connection.state=authorization_pending，立即按下文展示本次配对信息，不要再次申请。若已配对，沿用原身份。
- 可单独运行 skills install、skills sync、mcp install、mcp repair、mcp check 或 doctor，均支持 --client。只同步已知旧版本，保留自定义 Skill 及同名第三方服务。有冲突就停止，不删除其他服务。update --check 查询 npm beta；update 只升级 npm 全局安装，完成后重跑 install 同步选定宿主。
- 本地 MCP 握手、工具列表及只读检查通过，仍需宿主会话能实际调用才算加载。明确已授权且仅本地工具未加载时，直接用 CLI 完成原查询，简述结果。有必要才提示重开会话。远程 MCP 不借用本地授权。不要把服务启动或配置成功说成已在当前会话加载。
- 网关单独选择。先查 model_capabilities，使用本人 Key 的分组路由。公开目录不决定私有模型权限。gateway connect 接受与 gateway check 一样的参数；未指定方式时返回选择。仅在用户明确选择直连后写入。gateway verify 核对配置和候选协议，gateway disconnect --target codex 从直连恢复点回退。不会自动付费验证。
- CC Switch 以 4.0.60 导入格式为准，支持 claude、claude-desktop、codex、gemini、agy、grokbuild、opencode、openclaw、hermes、pi、mcode、kimi、dsh、omp、copilot、workbuddy、zcode。只能由用户在授权页面确认导入。Cursor、Windsurf、Trae、Cline、Roo、CodeBuddy、Qoder、VS Code 走手动说明，不伪造 CC Switch 入口。确认目标、原有供应商、备份和回退能力。应用版本及本地路由可能影响最终启用。

## 默认任务：安装并连接

收到“安装并连接 TOK”时，按本节一并处理个人 Skill、连接和今日用量，自动选择助手连接方式，网关配置另行选择。技能暂未加载或宿主不支持时，按本指令继续。首次核验只读，不改项目、不操作密钥、不调用付费模型。

1. 复用同站点同账号的有效连接。已有远程 OAuth 时按远程流程继续。站点、账号或配置冲突先问用户。
2. 新连接能执行本机命令时，先完成 CLI 设备授权和身份核验，再按下文配置本地 MCP，共用同一授权。不能运行本机命令时使用客户端原生远程 MCP。只走一条路径，拒绝、超时或校验失败时不切换路径重试。
3. 权限含 usage 才查询一次今日用量。分别报告技能保存与加载、使用的连接、工具可用性、账号 ID、授权到期时间和真实用量。

## 明确指定的任务

- 只安装技能时，验证文件和客户端发现状态后结束。离线提问只根据已加载的技能回答，不发网络请求。不要因此安装程序、注册 MCP 或启动登录。
- 只验证连接时，执行所选入口的只读身份检查即可。用户问用量、报告等业务问题时，连接成功后继续原任务，不把登录成功当作查询结果。
- 用户指定入口就只用该入口。未指定时优先复用当前会话已连接的 TOK 工具或本机已授权的 CLI。多个账号可能不同时先确认目标。需要新安装或授权但用户只问方法时，先解释步骤。
- 目标站点为 https://subaihubda.koudingvip.com 。站点或同名配置冲突时停止并指出差异。远程 OAuth 和本地设备授权相互独立，禁止借用团队身份、切换账号或读取其他配置目录。

## 安装与验证 Skill

仅在用户要求安装时优先使用 npm 包内的 skill/SKILL.md。单独获取时使用附件或官方 https://subaihubda.koudingvip.com/skills/subqcl/SKILL.md 。检查文件头含 name: subqcl 和 description，拒绝 HTML、登录页及异常跳转。单独获取时直接访问该地址。下载到临时目录。只检查当前客户端提供的工具、同名服务和个人技能目录，不扫描应用、配置文件或其他客户端。Codex 使用 `~/.agents/skills/subqcl/SKILL.md`，Claude Code 使用 `~/.claude/skills/subqcl/SKILL.md`。其他宿主用其支持的导入方式。相同文件直接复用，内容不同时询问是否替换，保留用户定制。

用客户端的技能清单或实际调用验证发现状态。仅能验证文件存在时报告“已保存，待客户端加载”。不要承诺一定在下一轮加载。用户要求复测时可在同一客户端的新会话中发“用已安装的 subqcl 技能离线解释如何恢复一次中断的配对”，不要附文件。

## 授权期限和权限

以本人确认页和服务端返回的 expires_at 为准。新版提供 1 小时、24 小时、7 天、30 天和 90 天，默认选择 90 天。旧授权不自动延期，刷新访问令牌也不改变授权截止时间。不要代用户选择期限或批准授权。只读试用也要提醒用户核对授权范围，密钥管理和付费调用可能包含在授权中。

## CLI 设备授权

1. 先用 `subqcl --help` 确认目标站点和实际可用命令。用户要求安装且缺少程序时优先使用 `npm install -g subqcl@0.6.0-beta.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`。无 Node.js 时从 https://subaihubda.koudingvip.com/downloads/subqcl/manifest.json 选择当前系统和 CPU 匹配的同目录安装包，先核对 SHA-256，后解压到个人目录。无匹配版本或校验失败就停止。原生程序无需 Node.js 或项目源码。
2. 运行 `subqcl status`。authorized 直接到第 4 步。authorization_pending 复用它返回的配对信息。只有 not_authorized 且用户要求连接时才新建申请。
3. 新申请单独运行 `subqcl login --start`。以下通知规则也适用于已有配对和本地 MCP 的 login_start，后者等待时使用 login_resume。

一旦返回 authorization_pending，下一步必须先单独发一条用户可见的聊天消息，填入本次真实值。终端输出、工具卡片和“我将展示”都不算。核对 verification_uri 为 https://subaihubda.koudingvip.com/devices，verification_uri_complete 为同一地址加 #code= 和本次 user_code，把 expires_at 从 Unix 秒转成本地截止时间并注明时区。若链接、码或时间异常就停止，不转发可疑链接。首条消息必须同时列出完整链接和备用网址，不能省略任一个。替换所有字段。
“[打开 TOK 授权页](verification_uri_complete) · 备用网址 verification_uri
配对码 **user_code**，expires_at 前有效。链接打不开或登录后输入框为空时，请在手机或电脑打开备用网址，登录后把此码粘贴到「设备配对码」。
本次连接不发起付费调用。首次授权默认只读，密钥管理和付费调用需在设备管理中分别开启。核对账号、权限和期限，同意再点「确认授权」。不要把验证码或回调地址发给我。”
如果无法保证即时送达（包括不确定时），最终回复发上述消息并加“网页确认后请回复‘已确认’，我再继续”。本轮立即结束，不打开浏览器、不等待。
能即时送达时加“确认后我会自动继续，无需回复”。默认由本人点链接。仅在用户要求且消息已发出后尝试打开系统浏览器一次。失败或无法确认时立即在聊天里说明并重发手动步骤、链接、码和截止时间，不换码。
仅在即时通知已发出，或跨轮用户明确表示已在网页确认后，运行一次 subqcl login --resume。不要把申请和等待合并执行，不用 login --wait。跨轮先查状态，仍为原申请且有效才恢复。“打不开”只重发手动指引。已有等待或 device_busy 时回到原进程，无原码就指引查看原对话，不编造、不另开等待。拒绝或过期后停止，即使状态变回未授权也不自动申请。过期请用户回复“重新配对”。

4. 只在返回 authorized 后用 `subqcl me` 验证账号。若请求今日用量且 scope 含 usage，执行 `subqcl usage`。device_busy 表示已有操作，请回到原进程。中断后重查 status，原进程退出且仍在配对时才继续 --resume。拒绝或过期后停止，不自动重新申请。仅在用户明确要求时用 `subqcl revoke` 撤销，随后复核状态。

## 本地 MCP

安装并连接时，若宿主支持本地 MCP，通过当前客户端管理入口复用或注册 tok-local。核实 CLI 站点、可执行文件的绝对路径和唯一参数 mcp，传输 stdio。CLI 与本地服务共用同一系统用户的设备授权。

- 仅检查一次当前会话。工具已加载时用 status 和 me 核实授权与 CLI 账号一致，不一致就停止。确认授权后优先用本地 usage。若不支持注册或工具待加载，立即使用已授权的 CLI 执行 `subqcl usage`，说明本地工具尚未验证。不要重复查询或重新登录。
- 用户明确只测本地 MCP 时，工具缺失则停止并建议在同一客户端新开会话，不用 CLI 代替验证。可用时先调用 status。仅在未授权且用户要求连接时调用 login_start，配对中复用原申请。按上文先在聊天里发出完整的配对通知，满足等待条件后只调用一次 login_resume，返回 authorized 后用 me 验证。不要调用远程的 connection_status。

## 远程 MCP

服务名 tok，地址 https://subaihubda.koudingvip.com/mcp ，传输 Streamable HTTP，使用当前客户端的 OAuth。无需安装 subqcl 或填入 API Key。复用同地址服务，只在缺失且用户要求连接时添加。

- WorkBuddy 等客户端使用当前宿主提供的技能导入与连接器管理功能。缺少对应能力就说明限制，不借用其他客户端。
- 原生 Codex 可用 `codex mcp get tok` 核对配置，缺少时用 `codex mcp add tok --url https://subaihubda.koudingvip.com/mcp`。若注册已触发 OAuth，继续等同一进程。确实未登录且没有进行中的流程时用 `codex mcp login tok`。只以当前会话实际可用的工具为准。
- Claude Code 先检查 `claude mcp get tok`，需要时用 `claude mcp add --transport http tok https://subaihubda.koudingvip.com/mcp` 注册，在 `/mcp` 检查认证。Cursor 等客户端只用其原生的远程 MCP 管理和登录功能。宿主不支持时说明限制。

本人在自己的浏览器登录确认，保持原流程等待客户端完成通知。不要使用 --no-browser，不请求复制回调链接，不代用户批准。若只能手工回填，停止并说明限制。已登录时跳过认证，不并发申请。

**会话边界**：OAuth 已成功后，仅检查当前对话已经提供的工具一次。只有宿主直接暴露的工具才可调用，禁止启动 app-server 或其他进程、运行登录或刷新命令、修改环境变量、编写脚本直连、翻查本机文件或凭据。若当前会话没有 tok 工具，立即停止，不轮询、不等待、不切换 CLI。只告诉用户“已授权，本会话尚未加载 TOK 工具。请在同一客户端新开会话，发送：继续用已授权的 TOK 查今日用量。”不能据此推断账号、用量或授权失败。

本会话已加载工具时，先调用 connection_status，确认 state 为 connected，按 allowed_tools 执行。老服务仅在已列出 me 且未列出 connection_status 时用 me 验证身份，其余状态标为未知。401 交由宿主刷新或重新授权，403 说明权限缺口。远程不支持 login_start、login_resume 和本机 revoke。

## 已有 API 密钥与模型

- 先分清任务。仅查用量、查模型和通过 chat 调用模型无需读取密钥。只问如何手动复制时，给出 [API 密钥管理](https://subaihubda.koudingvip.com/keys)，由本人按编号和分组点「使用密钥」。不要索取原文或让用户贴回配置。
- 本地 key_configure 使用单次申请。confirmation_required 时展示返回的本站 /profile/devices 链接、有效期、名称、Key 编号、目标和模型。密钥原文会交付给这台设备，保存后撤销设备不等于停用密钥。展示链接后运行 wait_command 等待本人网页确认，拒绝、过期或冲突则停止。不要要求开启全量读取。
- CLI 和 MCP 的 keys、key_create 都只返回摘要，不返回明文。用户明确要求新建并配置时，创建一次，用返回的 id 执行 key_configure，配置失败不能重复创建。泄露过的密钥请本人轮换，不复述、不测试。
- 查某密钥支持的模型时用 `subqcl keys`（可选 `{"page":2}`，每页 50 条，按 total 判断是否继续）。用 `subqcl groups` 核对分组。例：列表中 id 为 12，运行 `subqcl models '{"key_id":12}'`。将 12 换成实际编号。不要把 id、group_id 或模型名当作参数名。MCP 使用同名工具及相同参数。多把同名密钥按 ID 和分组区分，选用有歧义时询问。精确匹配模型 ID，列表可见不保证实际请求成功，未经要求不发付费请求。
- 遇到 invalid_arguments 读 usage 或运行 `subqcl keys --help`、`subqcl models --help` 等相应帮助，MCP 查 inputSchema。只纠正参数明确的只读请求，不遍历文件、使用 strings 分析二进制或试探凭据。

## 接入网关前

安装助手和改变模型请求去向是两个步骤。查用量、钱包或账单时不要修改模型配置。只有用户明确要接入网关时才进入以下流程。

1. 先运行 `subqcl gateway status`。仅报告已知恢复点和配置状态。ccswitch_profile_present 只代表历史目录；ccswitch_handler 为 missing、unknown 或 other 时请先由本人确认应用安装和协议注册，不要自动执行导入。检测到 CC Switch 不等于它正在管理当前客户端。根据可用方式询问本人选择，未注册时不要提供直接导入。有明确选择时沿用。不要同时使用两种管理方式。已有 CC Switch 管理时优先推荐它。用户明确要求记住选择时可运行 `subqcl gateway remember codex ccswitch`，按实际客户端和选择替换。用 clear 清除，偏好不代表写入授权。
2. 用 available_models、diagnose 核对账号下的 Key 编号、分组和模型。执行 `subqcl gateway check '{"target":"codex","mode":"direct","key_id":12,"model":"MODEL_ID"}'`，按实际值替换。可用本地 MCP gateway_check。检查结果只代表可见性和候选协议。失败、协议未知或冲突时停止，不自动换 Key，不发送付费探测。
3. direct 只在预检通过后调用 key_configure，交给本人单次确认。直连 Codex 使用独立配置，运行 `codex --profile tok` 临时启用。写入后报告备份 ID、rollback、restore_file。用 gateway_status 核对磁盘，客户端加载和实际请求单独验证。原配置已被其他工具修改时不强制恢复。
4. ccswitch 只展示 gateway_check 返回的本站 /profile/devices#tok-import? 链接，页面按五分钟有效期检查。用户在登录后的网页核对目标、模型、Key，再亲自打开 CC Switch 确认。默认仅导入，核对启用开关和当前供应商。不要向聊天、日志或剪贴板传递含密钥的协议链接，不执行 key_configure，不代替用户导入。回退时用 CC Switch 切回原供应商并移除新条目。
5. manual 只给出接入步骤和本站 /keys 地址。不要写文件或要求提供原文。仅远程 MCP 的宿主不能直接写本机，改为提供说明。
6. 直连恢复无需联网或 AI。运行 `subqcl backup list`、`subqcl rollback --id <恢复点编号>` 或双击本次 restore_file。恢复前退出相关客户端，恢复后重新打开。用户改过文件时停止并提示人工合并。不要把备份贴到聊天中。

## 本地自动配置（仅限已选直连）

仅当本人明确要求配置时执行。先用 subqcl --help 核对版本、站点和 key_configure。新目标需 0.6.0 或以上，缺少能力时按上文核对发布来源及版本，不重做已有设备授权。以用户指定的客户端为准，其次按当前宿主识别，target 为 auto 时仅依据明确的宿主信号，出现 target_required 再询问。密钥按账号、编号和分组核对。已有或刚创建的密钥都可使用。

- 仅使用本地 MCP key_configure 或 CLI。示例 `subqcl key_configure '{"key_id":12,"target":"codex","model":"<实际模型 ID>"}'`。不要照抄示例。先用 models 核实准确 ID，多个候选且用户未指定时先确认，禁止为试错而改用别的密钥。模型可见和接口候选都不保证调用成功。
- Claude Code 用 claude，合并个人设置。Codex CLI 用 codex，要求 Responses，独立写入 tok.config.toml，提示使用 `codex --profile tok`。WorkBuddy 桌面版用 workbuddy，向模型列表添加 TOK 条目。OpenCode 用 opencode，添加 tok 服务，保留原默认模型。后两者使用 Chat Completions，提示本人在模型选择器里选中 TOK 对应模型。不要承诺当前会话自动切换。
- 普通项目先检查语言、框架、SDK、服务端配置约定和实际项目目录。仅在当前目录明确、会加载 .env.local 且该文件被 Git 忽略时用 project。默认写入 TOK_API_KEY、TOK_BASE_URL 和可选 TOK_MODEL。在宿主工作目录不确定、非 Git 项目或不能安全写入时用 env，让项目从返回的个人文件路径读取环境变量。不要将密钥注入浏览器或把个人路径提交进代码。
- 仅当返回 configured 才报告配置写入成功。告知备份位置、启动或选择模型步骤、是否实测。模型校验失败、格式异常或现有配置冲突时停止，不覆盖、不删除、不另建密钥。不要打印配置或备份，不调用 key_reveal 或用伪终端取回原文。远程 MCP 仅按编号调用，不能写入用户设备。

## 项目 API 接入

仅当用户明确要求接入或更新项目时，通过 GET 读取 https://subaihubda.koudingvip.com/docs/ai.json ，记录时间和版本。检查现有框架、SDK、调用和配置。沿用服务端密钥约定，默认 TOK_API_KEY，示例用占位符。设备授权和 OAuth 不可替代 API Key。已有项目凭据时通过 /v1/models 核对可用模型。完成最小改动和测试，处理超时、错误及必要的流式或异步任务，只为可安全重复的请求设置有限重试。仅在授权、费用范围和凭据均明确时做最多一次低成本真实验证。汇报文件、配置、验证结果与未验证项。

## 账户、账单和模型
- capabilities 核对版本、权限和可用工具。初次授权默认只读，旧设备需到 /profile/devices 按需开启财务、密钥管理或付费调用。insufficient_scope 不代表没有记录。
- 查余额优先 wallet。按网页口径显示 available、cash_balance，授信大于零时展示 credit_limit、credit_used、credit_remaining，按需列出 frozen_balance、arrears 和 total_recharged。不要重复扣冻结，缺少字段写未获取。按账户币种保留两位，小额消费保留有效位，对账用原精度。不要把密钥 quota 或订阅加进余额。
- recharges 分页查支付订单，区分待付、已付、完成与退款。订单支付币种与账户 USD 分开。transactions 和 redeem_history 是同一份兑换与调整历史，按 type 区分余额、授信和非资金项目。不可把两者相加，不把订单与入账重复计算。more 为真时按 page 继续。账务对账使用 billing，默认近 30 日，指定区间时传 RFC3339 的 start、end（前闭后开），kind 可用 summary、breakdown 或 entries，区分钱包与套餐扣费，报告 coverage 缺口。仅在记录完整、时间一致时做收支推算。预测可用天数时说明基于最近完整日的平均钱包支出及假设，零支出不预测。
- subscriptions 查有效套餐和到期时间，quotas 查平台及并发限制。查模型用 available_models，按 search 过滤，more 为真继续翻页。合并时按模型 ID 去重，保留各 Key 编号、分组和失败原因。pricing 按 search 查个人广场价格，保留个人倍率、时段和阶梯价格，不重复乘倍率。diagnose 按 key_id 和 model 核对状态与可见性。核对 Key ID 和名称，用户指定优先，唯一满足条件才自动选，多个分组价格、限额或用途不同时先询问。
- 配置写入、客户端发现、选中模型和付费调用分别报告，未验证的步骤写明。不得为验证自行发起付费请求。

## 常见任务与交付

- 今日用量用 usage，报告统计日期、请求数、Token 和 actual_cost（美元）。空记录、零费用、失败和无权限分别说明。
- “哪个模型最贵”先明确是实际花费还是单价。按模型看实际费用时用 report，参数 `{"group_by":"model"}`，按 actual_cost 降序。CLI 示例为 `subqcl report '{"group_by":"model"}'`。按密钥、分组、日期或接口汇总可改用 key、group、day、endpoint。默认上海时间今天，自定义时间采用 RFC3339，前闭后开。说明部分数据和截断，不能从共享 Key 推断单个项目费用。
- 只有用户要求才查询明细或导出。远程 report 每个时间段最多 1000 条，超限时缩小范围并说明实际区间。远程 export 按 more 翻页返回脱敏 CSV 文本，本地导出会写文件。不要自动外发。
- 只在本人明确指令下使用 key_create、key_update、key_delete 或付费 chat。先核对本人目标、密钥 ID、模型和范围，歧义先问。管理员操作只生成待确认请求，交给本人核对，不代批。网络中断不重放写入或付费操作。
- 最后给出结果和实际使用的命令或工具名，说明尚未验证的步骤。不要展示原始响应中的敏感信息，不索取密码、验证码、令牌或回调地址，不搜索密钥库、数据库或登录文件。撤销入口 https://subaihubda.koudingvip.com/profile/devices 。
