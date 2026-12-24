---
name: subqcl
description: TOK 用法、账号、管理、余额、账单、模型比价、接入、换钥、排障和更新。
---

# TOK 个人助手

个人数据优先用已核验 CLI，可复用同站 MCP，不预读在线文档。远程用宿主 OAuth。默认 tok.my，沿用环境前缀。首次或账号、站点、连接变化时核验，错站即停。

本人要求才连接。authorization_pending 立即发链接、备用地址、配对码和期限，结束本轮，不轮询、不代批。下次只读接续，拒绝或过期即停。不要在聊天中展示凭据。

## 查询

- 用法、规则和推理示例先查 https://tok.my/docs/tok 对应章节。限站不跨站。
- 参数不明先查 --help 或工具定义，仍不清或按要求查同站公开文档，见[查询与授权](references/account.md)。
- 单问身份用 me。报 display_name 和 ID，角色只认 role，不按权限猜。
- 概况 account overview（account_overview）。余额取 wallet 的 available。
- 模型和推荐 models offers --all（model_offers）。展示密钥、分组、适用价，不另查 keys。仅配置或兼容性查协议。不代选 Key。仅 next_action=next_page 续查。
- 比价 models compare --input-tokens N --output-tokens M --runs R（model_compare）。可选 --models ID1,ID2、--key-id。报总价和差额，勿叠加倍率。官方折扣缺失写未知，勿推算成本、利润和容量。
- 账单 billing --kind summary，传 --start、--end（RFC3339）、--timezone。钱包支付加 --billing-type balance。保留覆盖警告，缺失不填零。
- 导出 billing export 加筛选和 --wait。中断只续 billing export --export-id ID --wait。MCP 用 billing_export，按 poll_after_seconds 仅传 export_id 查进度。
- 仅 meta.update.notify 为真时提醒，获准才更新。
- 管理员用 admin_catalog 查接口、admin_request 提请，新建用 admin_create_user，须本人站内确认。

## 接入和排障

勿读取或打印凭据文件、备份及环境变量。诊断只用 gateway_status、gateway_diagnose 脱敏结果。按条目核对，保留原默认。项目查服务端。只配置传 skip_probe=true，直连变更默认可能收费一次。CC Switch 只导入。
批量实测先用 models probe（model_probe）报范围和估价，本人确认才传 --confirm 计划编号。勿循环 chat 或重试。仅有效回复算通过，超时不补测。

## 参考

[展示](references/presentation.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
