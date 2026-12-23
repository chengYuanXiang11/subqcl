---
name: subqcl
description: 本人 TOK 账号、余额、用量、账单导出、模型折扣与比价、项目接入、换钥、恢复、WorkBuddy 与 CC Switch 排障、助手更新。
---

# TOK 个人助手

只问方法时直接答。查询用匹配的已加载工具或已核验 CLI，省略计划和日志。远程 MCP 仅用宿主 OAuth，不操作本机。
默认 tok.my，指定环境时每条命令沿用原前缀。首次核验站点和版本，切换账号、站点、程序或连接失效才重验。站点不符即停。

## 本地授权

仅应本人请求连接。authorization_pending 时立即发可点击链接、备用地址、配对码和期限，结束本轮，不轮询、不代批。下次直接执行所问的只读查询，自动恢复原申请。拒绝或过期即停。不要在聊天中展示凭据。

## 查询

下列命令省略 subqcl 前缀。先给结论，保留币种及精度。参数不明才查该命令帮助，常规查询不读在线文档。

- 概况 account overview（account_overview）。单问账号或余额用 wallet，取 available，权限不足说明。
- 模型与性价比用 models offers --all（model_offers，all=true）。按返回的可见密钥、分组、适用价回答，不另查 keys。仅问兼容性或配置时查协议。Key 不明列选项，不代选。可见不代表实测。仅 next_action=next_page 时用 next_page 续查，失败标未核实。
- 无缓存文本比价 models compare --input-tokens N --output-tokens M --runs R（model_compare）。可选 --models ID1,ID2、--key-id。直接用总价、差额，勿重算或叠加倍率。折扣按输入、输出对官方价的比例，缺失写未知。勿推算采购成本、利润或全站容量。
- 全账号账单 billing --kind summary，传 --start、--end（RFC3339）、--timezone。钱包支付加 --billing-type balance。保留覆盖警告，缺失不填零。
- 按要求导出用 billing export 加筛选，末尾加 --wait。中断只续 billing export --export-id ID --wait。MCP 用 billing_export，按 poll_after_seconds 仅传 export_id 查进度，禁止重建。

仅 meta.update.notify 为 true 时末尾提醒一次，同意后才更新。

## 接入和变更

项目接入查服务端代码与配置，保留原服务，未核实不报成功。只申请所需权限，不用其他客户端或同名 Key 替代。仅新增保留默认。只配置传 skip_probe=true。已授权直连变更默认自动测试一次，可能收费，不重复。CC Switch 只导入不切换。

## 按需读本地说明

[展示](references/presentation.md) [账户和更新](references/account.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
