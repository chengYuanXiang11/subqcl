# subqcl 0.7.0-beta.0 · TOK 开发站

面向个人账号的本地 CLI 与 stdio MCP。此版本只连接 https://subaihubda.koudingvip.com 。需配套的 0.7.0 服务端。npm 需要 Node.js 18 或以上。原生包未签名，发行清单提供 SHA-256 供核对完整性。

[安装与连接](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/INSTALL.en.md) · [设备管理](https://subaihubda.koudingvip.com/ai-integration)

## 从终端开始

```sh
npm install -g subqcl@0.7.0-beta.0 --include=optional --ignore-scripts
subqcl --help
subqcl status
```

使用 `subqcl install --client <client>` 安装 Skill、配套参考文件和本地 MCP。已有连接直接复用。终端用户需要登录时使用 `subqcl login --wait`，AI 宿主按安装指南选择交互方式。远程 MCP 独立授权，不提供本机配置功能。

## 权限与费用

配对时可以选择 API 密钥管理与模型调用。前者允许管理本人所有密钥，本机可获取完整凭据用于写入。实际变更受支持的客户端模型后，自动执行一次可能收费的短测试。预估高于 USD 0.01 或价格未知会跳过，实际按用量结算。后者允许助手发起普通付费调用。关闭权限不影响已保存的密钥。如需停用，请在密钥管理中处理。

## 按任务查看

- [账户与授权](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/account.md)
- [费用与余额](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/billing.md)
- [选择模型与密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/models.md)
- [密钥管理](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/keys.md)
- [模型接入](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/gateway.md)
- [保留模型，只换密钥](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/rotation.md)
- [故障诊断](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/diagnosis.md)
- [恢复](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/references/recovery.md)
- [WorkBuddy](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/workbuddy.md)
- [Codex](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/codex.md)
- [Claude Code](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/claude.md)
- [OpenCode](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/opencode.md)
- [Cursor](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/cursor.md)
- [Gemini CLI](https://github.com/chengYuanXiang11/subqcl/blob/v0.7.0-beta.0/skill/clients/gemini.md)

## 维护

`subqcl update --check` 检查 npm beta，升级后重新执行 install 同步宿主。用 `subqcl gateway status` 查看恢复点，用 `subqcl rollback --id <backup_id>` 离线回退。卸载前可先撤销设备、恢复配置，再用 `npm uninstall -g subqcl --ignore-scripts`。原生包由 release.sh 构建，npm 流程见 npm/BUILD.md。
