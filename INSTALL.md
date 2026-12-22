# TOK 助手 · 开发站 0.6.0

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

## 接入网关前

安装助手和改变模型请求去向是两个步骤。查用量、钱包或账单时不要修改模型配置。只有用户明确要接入网关时才进入以下流程。

1. 先运行 `subqcl gateway status`。仅报告已知恢复点和配置状态。ccswitch_profile_present 只代表历史目录；ccswitch_handler 为 missing、unknown 或 other 时请先由本人确认应用安装和协议注册，不要自动执行导入。检测到 CC Switch 不等于它正在管理当前客户端。根据可用方式询问本人选择，未注册时不要提供直接导入。有明确选择时沿用。不要同时使用两种管理方式。已有 CC Switch 管理时优先推荐它。用户明确要求记住选择时可运行 `subqcl gateway remember codex ccswitch`，按实际客户端和选择替换。用 clear 清除，偏好不代表写入授权。
2. 用 available_models、diagnose 核对账号下的 Key 编号、分组和模型。执行 `subqcl gateway check '{"target":"codex","mode":"direct","key_id":12,"model":"MODEL_ID"}'`，按实际值替换。可用本地 MCP gateway_check。检查结果只代表可见性和候选协议。失败、协议未知或冲突时停止，不自动换 Key，不发送付费探测。
3. direct 只在预检通过后调用 key_configure，交给本人单次确认。直连 Codex 使用独立配置，运行 `codex --profile tok` 临时启用。写入后报告备份 ID、rollback、restore_file。用 gateway_status 核对磁盘，客户端加载和实际请求单独验证。原配置已被其他工具修改时不强制恢复。
4. ccswitch 只展示 gateway_check 返回的本站 /profile/devices#tok-import? 链接，页面按五分钟有效期检查。用户在登录后的网页核对目标、模型、Key，再亲自打开 CC Switch 确认。默认仅导入，核对启用开关和当前供应商。不要向聊天、日志或剪贴板传递含密钥的协议链接，不执行 key_configure，不代替用户导入。回退时用 CC Switch 切回原供应商并移除新条目。
5. manual 只给出接入步骤和本站 /keys 地址。不要写文件或要求提供原文。仅远程 MCP 的宿主不能直接写本机，改为提供说明。
6. 直连恢复无需联网或 AI。运行 `subqcl backup list`、`subqcl rollback --id <恢复点编号>` 或双击本次 restore_file。恢复前退出相关客户端，恢复后重新打开。用户改过文件时停止并提示人工合并。不要把备份贴到聊天中。

## 安装及使用

请在当前 AI 客户端安装并连接我的 TOK 助手（https://subaihubda.koudingvip.com），完成后直接查询今天的用量。助手安装可自动选择连接方式。本次仅安装、连接和只读查询，不修改项目、不操作密钥、不发起付费调用。

一、准备技能和连接
优先审阅并使用同版本安装包内的 skill/SKILL.md，单独获取时 GET https://subaihubda.koudingvip.com/skills/subqcl/SKILL.md，核对来源、name: subqcl 和 description。按当前客户端的个人技能规范安装或复用；保留同名自定义内容。文件已保存和技能已加载要分别验证。若不支持技能或需要重载，按本指令继续。若旧版技能中的等待顺序不同，以本次配对步骤为准。
只查当前客户端已提供的工具、同名服务和个人技能目录，不遍历配置文件、应用目录或其他客户端。下载到临时目录。优先复用当前客户端同站点、同账号的有效连接。已完成远程 OAuth 就沿用远程连接。否则，能运行本机命令就使用下面的本地流程，不能运行命令才使用远程流程。只走一条路径，站点、账号或配置冲突时先问我。

二、本地流程
1. 复用可信的 subqcl 0.6.0。需要安装时优先运行 npm install -g subqcl@0.6.0-beta.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/ 。无 Node.js 时使用 GitHub 预发行版 https://github.com/chengYuanXiang11/subqcl/releases/tag/v0.6.0-beta.0 或本站 https://subaihubda.koudingvip.com/downloads/subqcl/manifest.json 中匹配平台的安装包，核对 SHA-256 后解压。校验异常停止。用 subqcl --help 核对站点和原生版本。
2. 先执行 subqcl status。authorized 直接到第 3 步。配对中复用原申请。只有 not_authorized 才单独执行 subqcl login --start。
一旦返回 authorization_pending，下一步必须先单独发一条用户可见的聊天消息，填入本次真实值。终端输出、工具卡片和“我将展示”都不算。核对 verification_uri 为 https://subaihubda.koudingvip.com/devices，verification_uri_complete 为同一地址加 #code= 和本次 user_code，把 expires_at 从 Unix 秒转成本地截止时间并注明时区。若链接、码或时间异常就停止，不转发可疑链接。首条消息必须同时列出完整链接和备用网址，不能省略任一个。替换所有字段。
“[打开 TOK 授权页](verification_uri_complete) · 备用网址 verification_uri
配对码 **user_code**，expires_at 前有效。链接打不开或登录后输入框为空时，请在手机或电脑打开备用网址，登录后把此码粘贴到「设备配对码」。
本次只查用量，不发起付费调用。首次授权默认只读，密钥管理和付费调用需单独开启。核对账号、权限和期限，同意再点「确认授权」。不要把验证码或回调地址发给我。”
如果无法保证即时送达（包括不确定时），最终回复发上述消息并加“网页确认后请回复‘已确认’，我再继续”。本轮立即结束，不打开浏览器、不等待。
能即时送达时加“确认后我会自动继续，无需回复”。默认由本人点链接。仅在用户要求且消息已发出后尝试打开系统浏览器一次。失败或无法确认时立即在聊天里说明并重发手动步骤、链接、码和截止时间，不换码。
仅在即时通知已发出，或跨轮用户明确表示已在网页确认后，运行一次 subqcl login --resume。不要把申请和等待合并执行，不用 login --wait。跨轮先查状态，仍为原申请且有效才恢复。“打不开”只重发手动指引。已有等待或 device_busy 时回到原进程，无原码就指引查看原对话，不编造、不另开等待。拒绝或过期后停止，即使状态变回未授权也不自动申请。过期请用户回复“重新配对”。
3. 收到 authorized 后执行 subqcl me。若支持本地 MCP，用当前客户端的管理入口注册或复用 tok-local，传输 stdio，命令为 subqcl 的绝对路径，唯一参数为 mcp。它和 CLI 共用设备授权，不再登录。工具已加载时用 status 和 me 核对同一账号；若尚未加载或不支持注册，不等待，直接通过已授权的 CLI 继续。只有权限包含 usage 时才用可用的本地工具 usage 或 subqcl usage 查询一次。

三、远程流程
在当前客户端复用或添加 tok，地址 https://subaihubda.koudingvip.com/mcp，传输 Streamable HTTP。仅在需要时启动一次原生 OAuth，由我在浏览器确认并自动回调，不用 --no-browser。授权成功后只检查当前会话的工具一次。若缺失，立即停止，提示我在同一客户端新开会话并发送“继续用已授权的 TOK 查今日用量”。不切换 CLI，不重复登录。新会话仍失败时请我检查客户端中的 TOK 连接是否已启用，不循环重开。工具可用时调用 connection_status，确认已连接且 allowed_tools 包含 usage 后再调用 usage。

四、核验与后续任务
全程用日常语言，只说当前要做什么和下一步，避免堆砌技术细节。简报实际连接方式、技能和工具状态、账号 ID、到期时间、今日请求数、Token 和实际费用 actual_cost（美元）。失败说明卡点和下一步，不能用零代替失败。403 时引导核对账号和用量权限。管理授权见 https://subaihubda.koudingvip.com/profile/devices。
以后按我的具体请求查询余额、按模型分析用量、管理本人密钥或调用模型。涉及写入或消费时核对目标，仅执行我明确要求的动作。管理员操作由本人在站点复核。禁止代批、索取回调地址或验证码、搜索凭据、启动 app-server 或写脚本绕过客户端。
余额优先 wallet，展示可用、现金、授信、已用和剩余信用及冻结，缺字段不当零，不混入密钥限额。支付订单查 recharges，入账及调账查 transactions，消费查 billing，套餐查 subscriptions，配额查 quotas。模型先查 available_models，结合 pricing 和 diagnose 核对价格、密钥编号、名称、分组及兼容性。有实质差异时先问我。
用户要使用已有密钥时先查 subqcl keys，必要时按 page 翻页，结合 groups 核对名称和分组。查询模型时，拿列表中的 id 作为正整数 key_id 调 models，不能传 id 或 group_id。模型列出仅表示可见，不能承诺调用成功。CLI 和 MCP 的 keys、key_create 都不返回明文。不要为查看而新建，不索取、不回显密钥。遇到 invalid_arguments 先看返回的参数或 subqcl models --help 等对应帮助，MCP 看工具参数定义，禁止用 strings 扫描程序。
仅当我明确选择直连时，用本机 key_configure，传 key_id 和 target。新目标需 subqcl 0.6.0 或以上。先核对客户端版本和模型 ID。按我指定的客户端或当前宿主选 target，Claude Code 用 claude，Codex CLI 用 codex，WorkBuddy 桌面版用 workbuddy，OpenCode 用 opencode。无法识别或多选时才问我。传精确 model。Codex 用 codex --profile tok，WorkBuddy 和 OpenCode 提醒选择 TOK 模型。普通项目仅在当前项目确认会加载且 Git 忽略 .env.local 时用 project，其他情况用 env 私有文件配合项目的服务端加载方式。冲突时不覆盖。写入成功与实际模型调用分开说明。新建后直接复用返回的编号，配置失败不要重复创建。收到 confirmation_required 时展示 https://subaihubda.koudingvip.com/profile/devices 的本次链接、Key 编号、目标、模型和有效期。展示本次链接后立即运行 wait_command 等待本人网页批准。无需长期开放全部密钥，已保存的密钥在撤销后仍有效。只汇报路径和状态，不读回文件，不执行 key_reveal，不在聊天显示密钥。仅远程、旧版本或本人要手动查看时，请我到 https://subaihubda.koudingvip.com/keys 点「使用密钥」。

五、仅当我明确要求接入或更新项目 API 时执行
每次先通过 GET 读取最新公开文档 https://subaihubda.koudingvip.com/docs/ai.json，无需凭据，记录获取时间与版本。依据文档检查语言、框架、SDK 和现有调用，用 /v1/models 核对已配置密钥可用的模型。直接完成最小且完整的改动，保留无关行为，处理认证、响应、超时、错误及需要的流式或异步流程。仅对可安全重复的操作做有界重试。遵循项目的服务端密钥约定，默认 TOK_API_KEY，只提供占位符，不把密钥写进前端、源码、日志或聊天。运行相关测试，凭据、费用范围和授权均已确认时，最多一次低成本真实验证，不重复提交计费任务。汇报文件、配置、文档时间、验证结果和未验证项。把必要问题一次问清，继续不受影响的工作。使用我们日常沟通的语言回复。
