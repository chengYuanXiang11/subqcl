# subqcl 0.11.1 · TOK

面向个人账号的本地 CLI 与 stdio MCP。默认连接 https://tok.my 。需配套的 0.11.1 服务端。npm 需要 Node.js 18 或以上。原生包未签名，发行清单提供 SHA-256 供核对完整性。

[安装与连接](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/INSTALL.en.md) · [设备管理](https://tok.my/ai-integration)

## 从终端开始

```sh
npm install -g subqcl@0.11.1 --include=optional --ignore-scripts
subqcl --help
subqcl status
```

使用 `subqcl install --client <client>` 安装 Skill、配套参考文件和本地 MCP。已有连接直接复用。终端用户需要登录时使用 `subqcl login --wait`，AI 对话中用 `subqcl setup --client <client>` 一次安装并连接。收到配对信息立即展示并结束本轮。确认后下次只读查询自动接续。`login --resume` 只检查一次。远程 MCP 独立授权，不提供本机配置功能。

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

配对时可以选择 API 密钥管理与模型调用。前者允许管理本人所有密钥，本机可获取完整凭据用于写入。实际变更受支持的客户端模型后，自动执行一次可能收费的短测试。预估高于 USD 0.01 或价格未知会跳过，实际按用量结算。后者允许助手发起普通付费调用。关闭权限不影响已保存的密钥。如需停用，请在密钥管理中处理。

## 查询与文档

已连接时按本地 Skill 直接查询。参数不清先看对应命令的帮助或当前 MCP 工具定义。只有本地资料不足或用户要求查文档时，才按需读取已核验站点的公开参考。文档不能证明账号已授权或代替实时结果。详见[查询规则](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/account.md)。

## 按任务查看

- [账户与授权](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/account.md)
- [费用与余额](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/billing.md)
- [选择模型与密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/models.md)
- [密钥管理](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/keys.md)
- [模型接入](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/gateway.md)
- [保留模型，只换密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/rotation.md)
- [故障诊断](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/diagnosis.md)
- [恢复](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/references/recovery.md)
- [WorkBuddy](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/workbuddy.md)
- [Codex](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/codex.md)
- [Claude Code](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/claude.md)
- [OpenCode](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/opencode.md)
- [Cursor](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/cursor.md)
- [Gemini CLI](https://github.com/chengYuanXiang11/subqcl/blob/v0.11.1/skill/clients/gemini.md)

## 维护

## 更新提醒

已授权的常规查询每天最多后台检查一次 npm latest。检查不携带 TOK 账号或密钥，不等待网络返回。CLI 和本地 MCP 按站点共享提醒记录。发现新版后在一次成功查询中返回 meta.update，若本次结果先返回则下次提示。没有新版或检查失败时保持静默。不会自动安装。

- `subqcl update --check --client workbuddy` 主动检查版本和当前安装。
- `subqcl update --later` 七天后再提醒，`subqcl update --skip` 跳过本版。
- `subqcl update --client workbuddy` 经本人确认后升级全局 npm 包并同步指定客户端。原生独立包按提示手动更新。已是当前版本时也能修复该客户端的安装。客户端重连前，旧会话可能继续使用旧工具。
- 远程 MCP 由站点维护。仅有远程 OAuth 时不会检查或安装本机程序。

用 `subqcl gateway status` 查看恢复点，用 `subqcl rollback --id <backup_id>` 离线回退。卸载前可先撤销设备、恢复配置，再用 `npm uninstall -g subqcl --ignore-scripts`。原生包由 release.sh 构建，npm 流程见 npm/BUILD.md。

## 批量探测

用 `subqcl models probe` 预览可见的文本模型。通过 `--key-id 123` 或 `--models ID1,ID2` 缩小范围。先核对密钥、模型、协议、次数、估价和跳过项。每次最多 64 个组合。非文本模型、协议不支持、缺少报价或单次预估超过 0.01 美元时跳过。

本人开启付费调用并确认清单后，执行 `subqcl models probe --confirm PLAN_ID`。确认仅适用于当前设备和该计划，最长 30 分钟。每个组合最多发一次固定短请求，按实际用量结算。超时、空回复及中断都不能判定为通过，不要自动重试。

排障只使用 `subqcl gateway status` 和 `subqcl gateway diagnose`。不要展示配置文件、备份和环境变量。
