# subqcl 0.14.1 · TOK

面向个人账号的本地 CLI 与 stdio MCP。默认连接 https://tok.my 。需配套的 0.14.1 服务端。本地使用 Node.js 22.13 或更高版本和 npm。一个包提供所有平台的 CLI、MCP 和 Skill。

[安装与连接](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/INSTALL.en.md) · [设备管理](https://tok.my/ai-integration)

## 从终端开始

以 WorkBuddy 为例，把 workbuddy 换成当前宿主编号即可。

```sh
npx -y --ignore-scripts subqcl@0.14.1 setup --client workbuddy
```

按 next_action 和 hint 完成授权。只安装时将 setup 换成 install。无需全局安装，已有全局版本保留。setup 会先安装 Skill、参考文件和独立的本地 MCP，再连接账号。先安装再加载 Skill。远程 MCP 使用独立 OAuth。

下文的 `subqcl` 代表安装结果中 `executable` 的绝对路径。脚本可以直接用 `cli_argv` 数组作为命令前缀，其中已有站点参数。首查概况用 `fallback_argv`，逐项传参。请勿把数组拼成 shell 字符串，也无需依赖 npx 缓存。

## 站点与客户端

使用 `subqcl site list` 查看已安装站点和默认选择。生产 prod、预发 pre、开发 A 站 dev、开发 B 站 subb 的登录与提醒独立。未指定站点时，只有单独安装生产站或本人设定默认值才自动选站。明确选择时在子命令前加 `--env prod`、`--env pre`、`--env dev` 或 `--env subb`。例如 `subqcl --env pre install --client workbuddy`。固定启动器绑定所在站点，冲突即停。用 `subqcl site default pre` 默认使用预发，`subqcl site default clear` 清除。

生产站首次配对优先使用所在地区的入口。中国大陆优先 https://token.autocoder.site，海外优先 https://tok.my。仅安装时也会记住 `--region cn` 或 `--region global` 的偏好。首次配对时，可信边缘地区信息可调整选择。备用入口只做匿名探测，已配对的账号固定使用原域名。两个入口均不可用时，请检查网络及服务状态，使用 `subqcl --env prod update --check` 检查新版。不要切换到开发或预发站。

用 `subqcl install --help` 查看自动适配的客户端。Claude Desktop 和 Windsurf 仅写本地 MCP。VS Code 仅适配默认用户配置，特殊配置、受管宿主或不兼容的 JSON 请使用宿主管理入口。工具注册与切换模型分开处理。

## 当前站点的业务查询

`subqcl recharge quote` 获取充值规则，加 `--amount 100` 试算。邀请码与返利用 `subqcl promotions`。在售套餐与本人订阅用 `subqcl subscriptions --include-plans`。昨日可见公告用 `subqcl changes list --period yesterday`，管理员查内部变更用 `subqcl admin changes list --period last_week`。

管理命令固定使用 admin 账号。示例为 `subqcl admin users create --email new@example.org --is-partner --preview` 和 `subqcl admin billing summary --id 42`。必须确认真实目标后再执行。

## 常用查询

```sh
subqcl account overview --format pretty
subqcl models offers --all --format table
subqcl models compare --input-tokens 100000 --output-tokens 20000 --runs 100 --format markdown
subqcl quotas --group-id 42
subqcl gateway doctor
subqcl ccswitch status
subqcl ccswitch import --target claude --key-id 42 --model YOUR_MODEL_ID --dry-run
```

42 为示例编号。密钥和分组分别选择。默认输出 JSON，常用查询支持 pretty、table 和 markdown。比价只按当前无缓存文本报价估算。批量报价一次最多检查 200 把密钥。仅当 next_action 为 next_page 时，沿用原筛选条件并传 --page 和 next_page 的值。查询失败的密钥不会触发翻页。CC Switch 预览不改配置，导入需本人在页面确认，默认不启用。

导出账单用 `subqcl billing export --wait`，最多等待一分钟。默认立即返回任务编号。后续用 `subqcl billing export --export-id YOUR_EXPORT_ID` 查询同一任务。只在本人要求导出时创建。

## 权限与费用

登录可查账号、用量、财务记录和密钥摘要。管理员可查脱敏列表与统计。本人可在登录时勾选「敏感操作」，也可稍后在设备管理开启。有财务与用量权限即可导出本人账单。敏感操作包括密钥管理和付费调用。管理员另可查详情、修改用户、调整余额，需通过后台安全验证。本地接入可以写入本人密钥，变更后的自动短测试可能收费，价格未知或估价超过 0.01 美元时跳过。关闭权限不会使已保存的密钥失效。

- `subqcl preflight --task test_connection` 检查已有配置的实测权限。`regression` 用于模型回归，必须预览并确认范围与费用。
- `subqcl accounts list` 查看本站保存的授权。`switch-account --new` 保留当前有效授权并申请新配对。`switch-account --account-id ID` 复用已核验的授权。用 `accounts bind --slot personal|admin --account-id ID` 显式绑定。管理命令只用 admin，其他命令只用 personal。首个管理员可兼任尚未绑定的 personal，普通账号登录只接管 personal。撤销已保存的授权使用 `accounts revoke --account-id ID`，也可指定 --slot personal 或 --slot admin。
- JSON 输出可用 `--fields state,returned_count` 选择顶层字段。错误、授权与关键告警保留。时间戳旁的 `expires_at_local` 含本地时区偏移。

## 管理员

登录后自动按服务端账号角色显示管理工具，查看目录不需要管理授权。管理员可在设备管理里为指定设备开启「敏感操作」，有效期最长 7 天且不超过登录期。用 `subqcl admin catalog --coverage` 核对本站实际可执行范围。支持的操作复用授权，后台原有身份复核和二次验证仍有效。用 `subqcl admin --help` 查看当前命令，再按需搜索接口或查看单项参数。不要在对话中提交密码、令牌或密钥。创建账号后即可登录。本人可用 --password-file 指定私有文件。未传则后端随机生成密码，本地仅返回私有文件路径，请取用后更改并删除。远程需管理员重置后交付。资金、批量和高影响操作先预览，确认后带原 request_id 和 confirmation_id 执行。创建、启停和增加余额使用同一个设备授权入口，写入回执可在 24 小时内按原请求编号查询。

## 查询与文档

查询当前账号用 `subqcl me --format table`。新版服务返回用户名或脱敏邮箱、账号 ID 和账号角色。角色与本次设备授权分开显示，旧服务未提供角色时不推断。

产品用法、业务规则和模型调用示例优先查 [TOK 官方手册](https://tok.my/docs/tok) 中的对应章节。个人账号数据用已核验的 CLI 或同站 MCP 直接查。助手参数不清先看命令帮助或工具定义，仍有疑问再查同站技术参考。用户限定站点时不跨站。文档不能证明账号已授权或代替实时结果。详见[查询规则](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/account.md)。

## 按任务查看

- [账户与授权](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/account.md)
- [费用与余额](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/billing.md)
- [选择模型与密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/models.md)
- [密钥管理](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/keys.md)
- [模型接入](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/gateway.md)
- [保留模型，只换密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/rotation.md)
- [故障诊断](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/diagnosis.md)
- [恢复](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/references/recovery.md)
- [WorkBuddy](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/workbuddy.md)
- [Codex](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/codex.md)
- [Claude Code](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/claude.md)
- [OpenCode](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/opencode.md)
- [Cursor](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/cursor.md)
- [Gemini CLI](https://github.com/chengYuanXiang11/subqcl/blob/v0.14.1/skill/clients/gemini.md)

## 命令返回约定

CLI 成功结果写 stdout。错误 JSON 写 stderr，退出码非零。账单轮询出错会保留 export_id 和 poll_error，继续查询原任务，避免重复创建。
`status` 同时报告 bindings 和 slots。无参数 revoke 不执行任何操作。共享授权需明确账号 ID。若要明确指定账号，请用 `accounts revoke --account-id ID`。
`gateway check --target claude-code --mode manual` 给出手动设置指引，无需登录。direct 和 ccswitch 需指定 key_id。项目配置只操作 Git 已忽略的 .env.local，诊断验证文件，不发起模型调用。

个人转接可使用 `subqcl --env dev --personal-only status`。此模式只使用个人绑定，不回退到管理账号，也不会接手其他入口发起的配对。

## 本人订单退款

用 `subqcl recharges` 找到本人订单，再用 `subqcl orders refund-check --order-id ID` 查看申请条件、试算和已核实的退款现金。未知金额保留为空。确认本人要求整单申请并已开启敏感授权后，用 `subqcl orders refund-request --order-id ID --reason "理由"` 提交。申请受理后仍需审核。超时只复查原订单，切勿重复提交。

## 版本和恢复

- `subqcl update notice --action current` 只读本站的本地提醒状态，不访问 npm，不占用提醒次数。可区分暂无信息、信息过期、暂无新版、有新版、已发出、稍后提醒和跳过。已发出只代表工具生成了提醒，无法确认宿主是否展示。

- `subqcl update --check --client workbuddy` 从当前 npm 源检查版本。只有本人确认后才运行 `subqcl update --client workbuddy --version X.Y.Z --confirm`，用检查结果中的确切版本替换 X.Y.Z。更新该宿主的本地 MCP 和受管 Skill，保留账号、其他服务与自定义文件。更新后重新连接并核对版本。
- `subqcl uninstall --client workbuddy` 预览移除本站 MCP。确认后加 `--confirm`，需要删除未修改的受管 Skill 时再加 `--remove-skill`。授权和恢复点保留。
- `subqcl backup list` 列出恢复点，`subqcl rollback --id ID` 按编号恢复。修改过的配置需先核对冲突。
- 本版在 `~/.config/subqcl-js/<env>` 独立保存授权与恢复点，首次使用需重新授权。遇到同名旧服务，先核对并在宿主中移除旧注册。无需迁移旧客户端文件。

管理员开启敏感操作后可按本站目录修改支付配置、分组和渠道，核对订单及试算后按明确要求退款。已有用户授信调整走后台专用入口。以当前站点管理目录中的 limits 为准，超限后不要拆单重试。

## 命令、设备与验收

`subqcl --help` 先列常用命令，`subqcl help billing` 按任务查找，`subqcl help all` 展开完整列表，`subqcl admin --help` 按管理账号展示快捷操作。成功结果写 stdout，错误 JSON 写 stderr。退出码 1 为一般故障，2 参数，3 配置，4 授权，5 业务或协议，6 网络或等待超时，8 安装或升级。网络错误提供 network_stage 和可识别的 network_code。轮询中断按 resume_command 续查。

`login --start` 默认返回手动链接。人工终端可用 `login --wait --open`，自动化可指定 `--no-open`。配对会报平台和 CLI 版本。只有新配对时显式传 `--share-device` 才尝试读取机器名及系统标识，发送短主机名和按站点、安装隔离的摘要。设备页只保留摘要前十位用于辨认。

`recharge quote --amount 20 --open`、`subscriptions --include-plans --open`、`billing export --export-id ID --open` 和 `status --open` 支持一次性只读预览。链接在本机等待 15 秒，服务器凭证 60 秒内有效。无桌面时使用返回的站点链接。请勿在不可信的共享主机上使用 --open。预览不会登录网站、支付、下载文件或修改权限。

`install --client workbuddy,opencode` 可按一份恢复点安装多个宿主。先检查全部目标，再验证本地 MCP。失败时恢复本次写入，保留用户自定义 Skill。支持主目录下的 CODEX_HOME、OPENCODE_CONFIG_DIR、XDG_CONFIG_HOME、GEMINI_CLI_HOME、COPILOT_HOME。受管客户端继续走宿主入口。
