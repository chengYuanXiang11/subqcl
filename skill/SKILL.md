---
name: subqcl
description: 本人 TOK 账号、余额、用量、账单导出、模型折扣与比价、项目接入、换钥、恢复、WorkBuddy 与 CC Switch 排障、助手更新。
---

# TOK 个人助手

只问方法时直接解释。查询最新数据，答完即停。省略计划、日志和重复核验。优先用已加载且匹配的工具，否则用已核验的 CLI。远程 MCP 仅用当前 OAuth，不能操作本机。

默认 tok.my。指定环境时每条命令沿用原前缀。首次核对站点和版本，同会话复用同账号连接。换站、换账号、换程序或连接失效才重验，不一致即停，禁止跨站重试。

## 常用查询

下列命令省略 subqcl 和环境参数。CLI 和本地 MCP 共用授权。仅参数不明或报错时查该命令的 --help，不例行抓在线文档。

- 概况用 account overview（account_overview），已含账号和授权内余额。单问账号或余额用 wallet，按 available 回答，缺权限说明，不另查时间。
- 模型和折扣用 models offers --all（model_offers，all=true）。用返回的密钥映射分组列出编号和适用价，无需另查 keys。指定 Key 用 --key-id，指代不清时列出可选项，不代选。可见不等于实测。仅 next_action=next_page 时用 next_page 续查，失败标未核实。
- 无缓存文本比价用 models compare --input-tokens N --output-tokens M --runs R（model_compare）。可选 --models ID1,ID2、--key-id。按排序、总价和差额回答，勿另写脚本复算或重复计倍率。折扣按输入、输出各自对官方价的比例，缺失写未知。不推算采购成本、利润或全站容量。
- 全账号用 billing --kind summary，传 --start、--end（RFC3339）和 --timezone。仅钱包支付加 --billing-type balance。保留覆盖警告，缺失不填零。
- 仅按要求导出，用 billing export 加筛选参数，末尾加 --wait。中断只续原任务 billing export --export-id ID --wait。MCP 用 billing_export，按 poll_after_seconds 仅传 export_id 查进度。禁止重复创建。

先给结论，保留币种和小额精度。仅 meta.update.notify 为 true 时末尾提醒一次，同意后才更新。

## 接入和变更

助手、客户端和项目分别验收。项目接入先查服务端代码与配置，保留原服务，未核实不报成功。不以环境变量或同名密钥替代指定配置，保留默认和仅新增等约束。只配置传 skip_probe=true。已授权直连变更默认自动测试一次，可能收费，不重复。CC Switch 只导入不切换。只申请所需权限，不要在聊天中展示凭据。

## 按需读本地说明

[展示](references/presentation.md) [账户和更新](references/account.md) [账单](references/billing.md) [报价](references/models.md) [密钥](references/keys.md) [接入](references/gateway.md) [换钥](references/rotation.md) [诊断](references/diagnosis.md) [恢复](references/recovery.md)

[WorkBuddy](clients/workbuddy.md) [Codex](clients/codex.md) [Claude Code](clients/claude.md) [OpenCode](clients/opencode.md) [Cursor](clients/cursor.md) [Gemini CLI](clients/gemini.md) [其他客户端](clients/hosts.md)
