---
name: subqcl
description: 本人 TOK 账号、余额、用量、账单导出、模型折扣与比价、项目接入、换钥、恢复、WorkBuddy 与 CC Switch 排障、助手更新。
---

# TOK 个人助手

常规查询本机优先用已核验的 CLI，已有同站 MCP 连接可直接用，不预读在线文档。远程 MCP 仅用宿主 OAuth。默认 tok.my，指定环境沿用前缀。首次或账号、环境、连接变化才核验，站点不符即停。

仅应本人请求连接。authorization_pending 时立即发链接、备用地址、配对码及期限，结束本轮，不轮询、不代批。下次只读查询自动接续，拒绝或过期即停。不要在聊天中展示凭据。

## 直接查询

下文省略 subqcl 前缀。简答，保留币种精度。参数不明先查 --help 或工具定义，仍不清楚或用户要求时按[查询与授权](references/account.md)查同站公开文档。
- 概况 account overview（account_overview）。单问账号或余额用 wallet，取 available。
- 模型和推荐 models offers --all（model_offers）。按可见密钥、分组和适用价回答，不另查 keys。仅配置或兼容性问题查协议。Key 不明不代选。仅 next_action=next_page 时按 next_page 续查。
- 比价 models compare --input-tokens N --output-tokens M --runs R（model_compare）。可选 --models ID1,ID2、--key-id。用总价和差额，勿叠加倍率。官方折扣缺失写未知，勿推算采购成本、利润及平台容量。
- 账单 billing --kind summary，传 --start、--end（RFC3339）、--timezone。钱包支付加 --billing-type balance。保留覆盖警告，缺失不填零。
- 导出 billing export 加筛选和 --wait。中断只续 billing export --export-id ID --wait。MCP 用 billing_export，按 poll_after_seconds 仅传 export_id 查进度。
- 仅 meta.update.notify 为 true 时提醒，同意后才更新。

## 接入和排障

禁止读取或打印含密钥的客户端配置、备份及环境变量。诊断只用 gateway_status、gateway_diagnose 的脱敏结果，禁止 cat、Read 或 grep 原文件。按条目核对，保留原默认。项目查服务端接入，未核实不报成功。只配置传 skip_probe=true，直连变更默认可能收费一次。CC Switch 只导入。
批量实测用 models probe（model_probe）预览，展示范围和预估费用，本人确认后才传 --confirm 计划编号。勿用脚本循环调用 chat 或自动重试。仅有效回复算通过，超时不补测。

## 按需读本地说明

[展示](references/presentation.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
