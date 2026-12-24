# subqcl 0.12.2 · TOK

面向个人账号的本地 CLI 与 stdio MCP。默认连接 https://tok.my 。需配套的 0.12.2 服务端。npm 需要 Node.js 18 或以上。原生包未签名，发行清单提供 SHA-256 供核对完整性。

[安装与连接](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/INSTALL.en.md) · [设备管理](https://tok.my/ai-integration)

## 从终端开始

以 WorkBuddy 为例，把 workbuddy 换成当前宿主编号即可。

```sh
npx -y --include=optional --ignore-scripts subqcl@0.12.2 setup --client workbuddy
```

按 next_action 和 hint 完成授权。只安装时将 setup 换成 install。无需全局安装，已有全局版本保留。setup 会先安装 Skill、参考文件和独立的本地 MCP，再连接账号。先安装再加载 Skill。远程 MCP 使用独立 OAuth。

下文的 `subqcl` 代表安装结果中 `executable` 的绝对路径。脚本可以直接用 `cli_argv` 数组作为命令前缀，其中已有站点参数。首查概况用 `fallback_argv`，逐项传参。请勿把数组拼成 shell 字符串，也无需依赖 npx 缓存。

## 站点与客户端

默认连接 https://tok.my。已安装旧测试版的用户首次切换时请执行上面的指定版本安装命令，再同步当前客户端。不同站点的授权彼此独立。

用 `subqcl install --help` 查看自动适配的客户端。Claude Desktop 和 Windsurf 仅写本地 MCP。VS Code 仅适配默认用户配置，特殊配置、受管宿主或不兼容的 JSON 请使用宿主管理入口。工具注册与切换模型分开处理。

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

42 为示例编号。密钥和分组分别选择。默认 JSON 兼容已有脚本，常用查询支持 pretty、table 和 markdown。比价只按当前无缓存文本报价估算。批量报价一次最多检查 200 把密钥。仅当 next_action 为 next_page 时，沿用原筛选条件并传 --page 和 next_page 的值。查询失败的密钥不会触发翻页。CC Switch 预览不改配置，导入需本人在页面确认，默认不启用。

导出账单用 `subqcl billing export --billing-type balance --wait`，最多等待一分钟。默认立即返回任务编号。后续用 `subqcl billing export --export-id YOUR_EXPORT_ID` 查询同一任务。只在本人要求导出时创建。

## 权限与费用

登录可查账号、用量、财务记录和密钥摘要。管理员可查脱敏列表与统计。本人可在登录时勾选「敏感操作」，也可稍后在设备管理开启。此授权包括密钥管理、账单导出和付费调用。管理员另可查详情、修改用户、调整余额，需通过后台安全验证。本地接入可以写入本人密钥，变更后的自动短测试可能收费，价格未知或估价超过 0.01 美元时跳过。关闭权限不会使已保存的密钥失效。

- `subqcl preflight --task test_connection` 检查已有配置的实测权限。`regression` 用于模型回归，必须预览并确认范围与费用。
- `subqcl accounts list` 查看本站保存的授权。`switch-account --new` 保留当前有效授权并申请新配对。`switch-account --account-id ID` 复用已核验的授权。每次只切换当前站点，绝不迁移权限。撤销已保存的授权使用 `accounts revoke --account-id ID`，当前授权用 `revoke`。
- JSON 输出可用 `--fields state,returned_count` 选择顶层字段。错误、授权与关键告警保留。时间戳旁的 `expires_at_local` 含本地时区偏移。

## 管理员

登录后自动按服务端账号角色显示管理工具，查看目录不需要管理授权。管理员可在设备管理里为指定设备开启「敏感操作」，默认关闭，过期或撤销后停止。支持的操作复用授权，后台原有身份复核和二次验证仍有效。用 `subqcl admin --help` 查看当前命令，再按需搜索接口或查看单项参数。不要在对话中提交密码、令牌或密钥。创建普通用户要求本站已开启邮箱重置密码，新用户自行设置初始密码。创建、启停和增加余额使用同一个设备授权入口，写入回执可在 24 小时内按原请求编号查询。

## 查询与文档

查询当前账号用 `subqcl me --format table`。新版服务返回用户名或脱敏邮箱、账号 ID 和账号角色。角色与本次设备授权分开显示，旧服务未提供角色时不推断。

产品用法、业务规则和模型调用示例优先查 [TOK 官方手册](https://tok.my/docs/tok) 中的对应章节。个人账号数据用已核验的 CLI 或同站 MCP 直接查。助手参数不清先看命令帮助或工具定义，仍有疑问再查同站技术参考。用户限定站点时不跨站。文档不能证明账号已授权或代替实时结果。详见[查询规则](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/account.md)。

## 按任务查看

- [账户与授权](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/account.md)
- [费用与余额](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/billing.md)
- [选择模型与密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/models.md)
- [密钥管理](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/keys.md)
- [模型接入](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/gateway.md)
- [保留模型，只换密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/rotation.md)
- [故障诊断](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/diagnosis.md)
- [恢复](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/references/recovery.md)
- [WorkBuddy](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/workbuddy.md)
- [Codex](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/codex.md)
- [Claude Code](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/claude.md)
- [OpenCode](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/opencode.md)
- [Cursor](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/cursor.md)
- [Gemini CLI](https://github.com/chengYuanXiang11/subqcl/blob/v0.12.2/skill/clients/gemini.md)

## 维护

## 更新提醒

已授权的常规查询每天最多后台检查一次 npm latest。检查不携带 TOK 账号或密钥，不等待网络返回。CLI 和本地 MCP 按站点共享提醒记录。发现新版后在一次成功查询中返回 meta.update，若本次结果先返回则下次提示。没有新版或检查失败时保持静默。不会自动安装。

- `subqcl update --check --client workbuddy` 主动检查版本和当前安装。
- `subqcl update --later` 七天后再提醒，`subqcl update --skip` 跳过本版。
- `subqcl update --client workbuddy` 经本人确认后更新已有的全局 npm 安装。独立程序按 next_argv 用 npx 同步指定客户端，保留授权。已是当前版本时也能修复该客户端的安装。客户端重连前，旧会话可能继续使用旧工具。
- 远程 MCP 由站点维护。仅有远程 OAuth 时不会检查或安装本机程序。

用 `subqcl gateway status` 查看恢复点，用 `subqcl rollback --id <backup_id>` 离线回退。用 `subqcl uninstall --client workbuddy` 预览，核对后加 `--confirm` 只移除本站 MCP。共享 Skill 需显式加 `--remove-skill`，仅完整托管且未修改的目录会移入私有备份。保留授权、恢复点和其他客户端。多 Node 安装按返回的 cli_installations 逐项核对。如要同时移除当前 Node 的全局包，预览及确认时加 `--npm-global`。其他环境请分别核实，也可在对应 Node 环境使用 `npm uninstall -g subqcl --ignore-scripts`。原生包由 release.sh 构建，npm 流程见 npm/BUILD.md。

## 批量探测

用 `subqcl models probe` 预览可见的文本模型。通过 `--key-id 123` 或 `--models ID1,ID2` 缩小范围。先核对密钥、模型、协议、次数、估价和跳过项。每次最多 64 个组合。非文本模型、协议不支持、缺少报价或单次预估超过 0.01 美元时跳过。

本人开启敏感操作并确认清单后，执行 `subqcl models probe --confirm PLAN_ID`。确认仅适用于当前设备和该计划，最长 30 分钟。每个组合最多发一次固定短请求，按实际用量结算。超时、空回复及中断都不能判定为通过，不要自动重试。

排障只使用 `subqcl gateway status` 和 `subqcl gateway diagnose`。不要展示配置文件、备份和环境变量。
