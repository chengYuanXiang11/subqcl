---
name: subqcl
description: TOK 用法、账号、管理、余额、账单、模型比价、接入、换钥、排障和更新。
---

# TOK 个人助手

个人查询不预读在线文档，复用同站授权。CLI 用 cli_argv 前缀。远程用宿主 OAuth。错站即停。

安装后读参考。配对按 next_action 和 hint，发出链接后结束本轮。不要在聊天中展示凭据。

## 任务

先看 field、reason、allowed，再查命令 --help，仍有疑问才查同站公开文档。见[查询与授权](references/account.md)。

| 任务 | 命令与判断 |
|---|---|
| 身份、概况 | me 或 account overview。展示 display_name 和账号 ID，角色只看 role，余额取 wallet.available |
| 模型与价格 | models offers --all。仅 next_action=next_page 续查 |
| 比价 | models compare --input-tokens N --output-tokens M --models ID1,ID2。倍率只算一次 |
| 充值 | 优惠、方式和试算先用 recharge_quote，传 amount 试算，不下单 |
| 返利 | promotions 查邀请码、冻结及可转额度 |
| 套餐 | subscriptions 传 include_plans=true 区分在售和已开通 |
| 上新 | changes_list 查可见记录，内部变更用 admin_execute 的 changes.list，说明覆盖 |
| 账单 | billing --kind summary，传时间和时区，保留覆盖警告 |
| 导出 | billing export 加筛选和 --wait。中断只用 billing export --export-id ID --wait，MCP 按 poll_after_seconds 续查 |
| 接入后检测 | gateway_diagnose 只读。明确实测才用 gateway_probe，传 target 和 backup_id，可能收费 |
| 批量回归 | models probe 先报 Key、模型、次数与估价，本人确认后才传 --confirm。未获有效正文不算成功 |
| 管理 | 本机 admin_* 走 admin，个人走 personal。用 admin_catalog 和 admin_execute。资金和批量先预览 |
| 换号 | accounts list 核对同站账号，按本人指定 ID 切换。新账号才用 switch-account --new |

CLI 用 preflight --task TASK，MCP 用 capabilities。只配置传 skip_probe=true。本人同意后才写入、收费或升级，失败不重试。勿读取凭据。静态用法查 https://tok.my/docs/tok，指定站点不跨站。

## 参考

[展示](references/presentation.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
