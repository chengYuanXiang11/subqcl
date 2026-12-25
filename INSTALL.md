# TOK 助手 0.13.3

只在目标站点 https://tok.my 操作，复用同账号授权。站点不符即停。已有远程 OAuth 或无终端时直接用本站 /mcp，由本人确认后查 connection_status。工具未加载就提示在同一客户端重连。

## 本机接入

先把 CLIENT 换成当前宿主编号，例如 workbuddy、codex 或 codex-desktop，然后执行一次。

```sh
npx -y --ignore-scripts subqcl@0.13.3 setup --client CLIENT
```

先完成安装，再加载新版 Skill。安装会一起补齐官方参考文件，保留自定义内容和其他服务。仅安装时将 setup 换成 install，完成后停止。无需全局安装。需要 Node.js 22.13 或以上和 npm，缺少本地运行环境时可使用本站远程 MCP。

下文的 subqcl 代表安装结果中的 executable 或已核验的本机程序。按 cli_argv 传递程序路径及站点参数，路径和参数逐项传递，环境参数只加一次。用 subqcl --help 核对版本和站点。已安装时用 subqcl setup --client CLIENT 接入，修复时用 subqcl install --client CLIENT。本站 /downloads/subqcl/manifest.json 提供 npm 包的 SHA-256。

## 按返回结果继续

- 按 next_action 和 hint 操作。show_authorization 的链接、备用地址、配对码和期限分别取自 connection 中的 verification_uri_complete、verification_uri、user_code、expires_at。本人确认，发出即结束本轮。
- 确认后执行一次 account_overview。若本地 tok-local 未加载，按 fallback_argv 执行 subqcl account overview，自动接续原申请。用 gateway_status.version 和 site 核对宿主实际加载的版本和站点。
- 没有 connection 才查 subqcl status。仅在本人要求连接且未授权时用 subqcl login --start。只核对进度用 subqcl login --resume 一次。device_busy 表示设备忙，勿重复配对。
- host_managed_mcp 时由宿主管理 MCP。Codex 可单独用 subqcl skills install --client codex。缺少参考文件时用相同版本的 install 补齐，不要覆盖自定义文件。

## 后续查询

概况中的余额看 wallet 或授权范围内的 balance，今日分模型消费看 group_by=model 的 actual_cost。查报价用 subqcl models offers --all，比价用 subqcl models compare，指定导出用 subqcl billing export。产品用法查[本站手册](/docs/tok)。任务参数见 [Skill](/skills/subqcl/SKILL.md)，授权、更新和故障恢复见[账户说明](/skills/subqcl/references/account.md)。仅按本人要求写入或付费，批量探测前确认范围与估价。

工具名、参数和回执仅供内部执行。默认用自然语言说明结果，不向用户复述命令、字段或内部编号。后续优先复用同站同账号 MCP 或 cli_argv。

先确认站点。生产诊断用 node ~/.config/subqcl-js/prod/bin/subqcl.cjs doctor --json。开发站将目录 prod 换成 dev，在 doctor 前加 --env dev。禁止读取 .npmrc、凭据文件、历史任务或无关目录，不要无参试探写命令。
