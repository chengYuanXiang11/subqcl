---
name: subqcl
description: 使用个人 TOK 查余额、用量、账单和模型价格，接入或增加模型、更新 API Key、恢复配置、排查 WorkBuddy 卡住或 502、处理 CC Switch 与设备授权。仅限本人授权的 TOK 操作，不处理其他服务、团队管理或通用编程任务。
---

# TOK 个人助手

先识别用户想查、想改，还是只想了解方法。保留原任务，授权或打开新对话后继续。只问方法时不安装、不申请、不修改、不调用付费模型。

用宿主实际提供的工具。CLI 与本地 tok-local 共享设备授权。远程 tok 只用当前 OAuth 工具，不能操作本机文件。配置和排障始终绑定用户选中的客户端与密钥，禁止用 Shell 变量、其他客户端或同名 Key 替代。不要在聊天中展示凭据。

先核对站点和当前宿主，单独确认用户实际要配置的目标。默认连接 tok.my。明确指定其他环境时，所有命令（包括授权等待、备份与恢复）都沿用本次参数，只复用同站点同账号的连接。工具站点或版本不匹配时停止使用该工具，不跨站回退。按[展示规范](references/presentation.md)给出结果。

常规查询先调用最匹配的一个工具，数据足够就直接答，不做无关预检、进度播报或重复验证。已连接时查账号及余额只用 wallet。查模型和折扣直接用 model_offers(compact=true)，CLI 用 subqcl models offers --compact。offer_groups 每组的 models 共用 quote 内的分组、价格和可见密钥，报价已计倍率。按组一行报模型、Key、折扣和单价，模型 ID 只列一次，连续编号可写完整首尾范围。折扣只看各档 input_ratio_to_official 和 output_ratio_to_official，缺失或 null 写未知。可见未实测、失败、缺价和分页各简述一次。需要详细规则才读下方参考。仅执行用户所问，不自行查账验证现价、写记忆或改项目。参数不明先看对应命令 --help 或 MCP inputSchema。错误只按明确提示纠正，不反复猜测。只做配置时传 skip_probe=true 跳过付费测试。

## 按当前任务只读对应说明

- 登录、权限或缺少模块 → [账户](references/account.md)
- 查余额、充值、今天分模型实扣 → [账单](references/billing.md)
- 选模型、比较密钥名称与价格 → [模型](references/models.md)
- 管理账户密钥 → [密钥](references/keys.md)
- 首次接入或再加模型 → [接入](references/gateway.md)
- 只换现有凭据 → [换钥](references/rotation.md)
- 卡住、模型不可用、502 或测试 → [诊断](references/diagnosis.md)
- 还原配置 → [恢复](references/recovery.md)

需要本地接入时再读对应客户端说明：[WorkBuddy](clients/workbuddy.md)、[Codex](clients/codex.md)、[Claude Code](clients/claude.md)、[OpenCode](clients/opencode.md)、[Cursor](clients/cursor.md)、[Gemini CLI](clients/gemini.md)、[桌面端、编辑器及其他宿主](clients/hosts.md)。

模块权限由服务端判断。未授权时只补所需模块。未要求跳过时，已授权的本地直连新增、换钥会在实际改变后自动测试一次，可能收费。无需重复实测。工具成功返回不保证业务成功，按实际证据报告结果和未完成项。
