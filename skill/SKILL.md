---
name: subqcl
description: TOK 用法、账号、管理、余额、账单、模型比价、接入、换钥、排障和更新。
---

# TOK 个人助手

个人查询不预读在线文档，复用同站同账号的授权。CLI 用安装结果的 cli_argv 作命令前缀，或用已核验的程序。远程用宿主 OAuth。错站即停。

先完成安装再加载参考文件。配对按 next_action 和 hint 处理，发出授权信息就结束本轮，由本人确认。不要在聊天中展示凭据。

## 按任务选命令

沿用已核验的站点参数。已有结果足够就直接回答。参数不明先看 field、reason、allowed，再查具体命令 --help，仍有疑问才查同站公开文档。见[查询与授权](references/account.md)。

| 任务 | 命令与判断 |
|---|---|
| 身份、概况 | me 或 account overview。展示 display_name 和账号 ID，角色只看 role，余额取 wallet.available |
| 模型与价格 | models offers --all。仅 next_action=next_page 续查。列 Key、分组和适用价，不代选 |
| 比价 | models compare --input-tokens N --output-tokens M --runs R，可加 --models ID1,ID2。倍率只算一次 |
| 账单 | billing --kind summary，传 RFC3339 起止和时区，保留覆盖警告 |
| 导出 | billing export 加筛选和 --wait。中断只用 billing export --export-id ID --wait，MCP 按 poll_after_seconds 续查 |
| 接入后检测 | gateway_status 核对条目。只读用 gateway_diagnose。用户明确要求实测才用 gateway_probe，传 target 和 backup_id，可能收费 |
| 批量回归 | models probe 先报 Key、模型、次数与估价，本人确认后才传 --confirm。未获有效正文不算成功 |
| 管理 | 管理员先用 admin_catalog 查执行条件，按要求用 admin_execute。批量修改先预览 |
| 换号 | accounts list 核对同站账号，按本人指定 ID 切换。新账号才用 switch-account --new |

登录可查，敏感操作由本人勾选，仅 CLI 可用 preflight --task TASK 检查。MCP 用 capabilities 核对权限。只配置传 skip_probe=true。未要求不写入、不收费，不重复写入或补测。勿读取凭据、备份或环境变量。仅 meta.update.notify 为真时提醒，获准才升级。用法和规则查 https://tok.my/docs/tok，指定站点用本站同路径，不跨站。

## 参考

[展示](references/presentation.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
